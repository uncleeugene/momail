package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadYAML(t *testing.T, body string) (*Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(p, []byte("address: \"2:5083/85\"\n"+body), 0o600)
	return Load(p)
}

func TestJobsConfig(t *testing.T) {
	c, err := loadYAML(t, `
tosser: {command: "motoss toss scan", after_session: true}
jobs:
  backup: {command: "backup.sh"}
semaphores:
  - {path: /f/a, toss: true}
  - {path: /f/b, run: backup}
  - {path: /f/c, action: "poll 5083/444 normal"}
tasks:
  - {cron_spec: "@daily", action: "call 2:5083/444"}
  - {cron_spec: "@hourly", toss: true}
triggers:
  - {masks: ["*.tic"], run: backup}
  - {masks: ["*.req"], action: scan}
`)
	if err != nil {
		t.Fatal(err)
	}
	if j := c.Jobs["toss"]; j == nil || j.Command != "motoss toss scan" || !j.AfterSession {
		t.Errorf("tosser not folded into jobs: %+v", c.Jobs)
	}
	if c.Semaphores[0].Run != "toss" || c.Tasks[1].Run != "toss" {
		t.Errorf("toss: true is not run: toss: %+v %+v", c.Semaphores[0], c.Tasks[1])
	}
	a, err := ParseAction(c.Semaphores[2].Action, 2)
	if err != nil || a.Verb != "poll" || a.Address != "2:5083/444" || a.Flavor != "normal" {
		t.Errorf("action: %+v %v", a, err)
	}

	for body, want := range map[string]string{
		"jobs: {x: {command: a}}\nsemaphores: [{path: /f, run: y}]\n":            `runs job "y", which is not in 'jobs'`,
		"semaphores: [{path: /f, toss: true}]\n":                                 "no tosser is configured",
		"tosser: {command: a}\njobs: {toss: {command: b}}\n":                     "both 'tosser' and 'jobs.toss'",
		"jobs: {x: {command: a}}\ntasks: [{cron_spec: x, run: x, command: y}]\n": "needs one of",
		"triggers: [{masks: [x]}]\n":                                             "needs one of",
		"tasks: [{cron_spec: x, action: dance}]\n":                               `unknown action "dance"`,
		"tasks: [{cron_spec: x, action: call}]\n":                                "needs an address",
		"tasks: [{cron_spec: x, action: \"poll 2:5083/444 fast\"}]\n":            "flavor must be",
		"tasks: [{cron_spec: x, action: \"call not-an-address\"}]\n":             "not-an-address",
		"tasks: [{cron_spec: x, action: \"scan now\"}]\n":                        "takes no arguments",
		"jobs: {x: {}}\n":                       `job "x" needs a 'command'`,
		"jobs: {\"two words\": {command: a}}\n": "one word",
	} {
		_, err := loadYAML(t, body)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", body, err, want)
		}
	}
}
