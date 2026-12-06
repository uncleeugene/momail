package api

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/uncleeugene/momail/binkp"
	"github.com/uncleeugene/momail/config"
	"github.com/uncleeugene/momail/ftn"
	"github.com/uncleeugene/momail/jobs"
	"github.com/uncleeugene/momail/logstream"
	"github.com/uncleeugene/momail/logutil"
	"github.com/uncleeugene/momail/monitor"
	"github.com/uncleeugene/momail/scheduler"
)

//go:embed web
var webFiles embed.FS

// authCookie holds the API token for the dashboard, so the token never has
// to appear in a URL.
const authCookie = "momail_token"

// Start initializes the HTTP API server.
func Start(ctx context.Context, cfg *config.Config, reloadFunc func()) {
	if cfg.APIPort == 0 {
		return
	}

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.APIListen, fmt.Sprint(cfg.APIPort)),
		Handler:           NewHandler(cfg, reloadFunc),
		ReadHeaderTimeout: 10 * time.Second,
	}

	if cfg.APIToken == "" && !isLoopback(cfg.APIListen) {
		log.Println(logutil.Warn("API listens on %s without api_token: anyone who can reach it can control the mailer.", server.Addr))
	}

	go func() {
		log.Println(logutil.Info("API server listening on %s", server.Addr))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Println(logutil.Error("API server error: %v", err))
		}
	}()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdownCtx)
	}()
}

// NewHandler returns the API and dashboard handler with all its protections.
func NewHandler(cfg *config.Config, reloadFunc func()) http.Handler {
	web, _ := fs.Sub(webFiles, "web")
	static := http.FileServer(http.FS(web))

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/dashboard", http.StatusFound)
	})
	mux.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		// Old bookmarks carry ?token=: store it in the cookie and drop it
		// from the address bar.
		if t := r.URL.Query().Get("token"); t != "" && validToken(cfg, t) {
			setAuthCookie(w, r, t)
			http.Redirect(w, r, "/dashboard", http.StatusFound)
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		static.ServeHTTP(w, r2)
	})
	mux.Handle("/dashboard/", http.StripPrefix("/dashboard", static))

	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) { handleLogin(w, r, cfg) })
	mux.HandleFunc("/api/logout", handleLogout)
	mux.HandleFunc("/api/status", handleStatus)
	mux.HandleFunc("/api/control", func(w http.ResponseWriter, r *http.Request) { handleControl(w, r, cfg, reloadFunc) })
	mux.HandleFunc("/api/queue", handleQueue)
	mux.HandleFunc("/api/queue/", func(w http.ResponseWriter, r *http.Request) { handleQueueItem(w, r, cfg) })
	mux.HandleFunc("/api/nodelist/", func(w http.ResponseWriter, r *http.Request) { handleNodelist(w, r, cfg) })
	mux.HandleFunc("/api/sessions", handleSessions)
	mux.HandleFunc("/api/stats", handleStats)
	mux.HandleFunc("/api/links", func(w http.ResponseWriter, r *http.Request) { handleLinks(w, r, cfg) })
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) { handleHealth(w, r, cfg) })
	mux.HandleFunc("/api/partials", func(w http.ResponseWriter, r *http.Request) { handlePartials(w, r, cfg) })
	mux.HandleFunc("/api/events", handleEvents)
	mux.HandleFunc("/api/stream", handleStream)
	mux.HandleFunc("/api/logstream", logstream.ServeWs)

	return securityHeaders(hostCheck(cfg, sameOrigin(authMiddleware(cfg, mux))))
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// securityHeaders keeps the dashboard from being framed (clickjacking) and
// from running any script but its own.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		next.ServeHTTP(w, r)
	})
}

// hostCheck defends an API without a token against DNS rebinding: a web page
// whose domain is made to resolve to this machine would otherwise count as
// same-origin. Without a token only requests addressed to a loopback name or
// to the configured listen address are served.
func hostCheck(cfg *config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.APIToken == "" {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			host = strings.Trim(host, "[]")
			if !isLoopback(host) && (host != cfg.APIListen || cfg.APIListen == "0.0.0.0" || cfg.APIListen == "::") {
				http.Error(w, "Forbidden: without api_token the API only answers requests to localhost. Set api_token to use it under another name.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin rejects cross-site requests that change state or open a stream.
// Browsers always send Origin on such requests; API clients that send none
// are let through (they cannot be driven by another web site).
// State-changing requests with a body must also be JSON: a plain HTML form
// cannot send that, and a cross-site script cannot without a CORS
// preflight, which this server never grants.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		isStream := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
		changes := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
		if (isStream || changes) && !originMatches(r) {
			http.Error(w, "Forbidden: cross-site request", http.StatusForbidden)
			return
		}
		if changes && r.ContentLength != 0 {
			ct := r.Header.Get("Content-Type")
			if i := strings.Index(ct, ";"); i >= 0 {
				ct = ct[:i]
			}
			if strings.TrimSpace(strings.ToLower(ct)) != "application/json" {
				http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// originMatches reports whether the request's Origin, if any, is this server.
func originMatches(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func validToken(cfg *config.Config, token string) bool {
	return cfg.APIToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(cfg.APIToken)) == 1
}

func setAuthCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int((90 * 24 * time.Hour).Seconds()),
	})
}

// authMiddleware requires the API token, from the Authorization header, the
// dashboard's cookie or (for older clients) a ?token= parameter. The
// dashboard's own files and the login endpoint are open: they hold no data.
func authMiddleware(cfg *config.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.APIToken == "" || !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/login" || r.URL.Path == "/api/logout" {
			next.ServeHTTP(w, r)
			return
		}
		token := ""
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimPrefix(h, "Bearer ")
		} else if c, err := r.Cookie(authCookie); err == nil {
			token = c.Value
		} else {
			token = r.URL.Query().Get("token")
		}
		if !validToken(cfg, token) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleLogin tells whether a token is required (GET) and exchanges a valid
// token for the dashboard's cookie (POST {"token": "..."}).
func handleLogin(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"auth_required": cfg.APIToken != ""})
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use GET or POST")
		return
	}
	if cfg.APIToken == "" {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "auth_required": false})
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !validToken(cfg, body.Token) {
		time.Sleep(500 * time.Millisecond) // slow down guessing
		writeError(w, http.StatusUnauthorized, "wrong token")
		return
	}
	setAuthCookie(w, r, body.Token)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: authCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"status": "error", "message": msg})
}

func writeOK(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "message": msg})
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, monitor.GetStatus())
}

func handleQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, monitor.Queue.Get())
}

func handleQueueItem(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	addrStr := strings.TrimPrefix(r.URL.Path, "/api/queue/")
	listFiles := strings.HasSuffix(addrStr, "/files")
	addrStr = strings.TrimSuffix(addrStr, "/files")
	if addrStr == "" {
		writeError(w, http.StatusBadRequest, "address required")
		return
	}

	target, err := ftn.ParseFidoAddress(addrStr, cfg.ParsedAddress.Zone)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid address")
		return
	}

	if listFiles {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		files := binkp.ListQueuedFiles(cfg, target)
		if files == nil {
			files = []binkp.QueuedFile{}
		}
		writeJSON(w, http.StatusOK, files)
		return
	}

	switch r.Method {
	case http.MethodDelete:
		deleteQueue(w, r, cfg, target)
	case http.MethodPatch:
		updateQueue(w, r, cfg, target)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func updateQueue(w http.ResponseWriter, r *http.Request, cfg *config.Config, target *ftn.FidoAddress) {
	var update struct {
		Flavor    *string `json:"flavor"`
		Suspended *bool   `json:"suspended"`
	}
	if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	if update.Suspended != nil {
		hldPath, err := scheduler.GetHoldFilePath(cfg, target)
		if err == nil {
			if *update.Suspended {
				if err := scheduler.CreateHoldFile(hldPath, "suspended via API"); err != nil {
					log.Println(logutil.Error("API: Failed to suspend %s: %v", target, err))
					writeError(w, http.StatusInternalServerError, "failed to suspend node")
					return
				}
				log.Println(logutil.Info("API: Suspended node %s", target))
			} else {
				os.Remove(hldPath)
				log.Println(logutil.Info("API: Unsuspended node %s", target))
			}
		}
	}

	if update.Flavor != nil {
		flows := binkp.FindFlowFiles(cfg, target)
		if len(flows) > 0 {
			newPath, err := scheduler.GetPollFilePath(cfg, target, *update.Flavor)
			if err == nil {
				newExt := filepath.Ext(newPath)
				for _, flow := range flows {
					oldExt := filepath.Ext(flow.Path)
					if oldExt == newExt {
						continue
					}
					dest := strings.TrimSuffix(flow.Path, oldExt) + newExt
					if err := os.Rename(flow.Path, dest); err != nil {
						log.Println(logutil.Error("API: Failed to change flavor for %s: %v", target, err))
					} else {
						log.Println(logutil.Info("API: Changed flavor for %s to %s", target, *update.Flavor))
					}
				}
			}
		}
	}

	scheduler.TriggerScan("queue changed via API")
	writeOK(w, "Node updated")
}

// deleteQueue removes a node's flow files. With ?delete_files=true it also
// deletes its netmail bundles, deletes the flow entries marked for deletion
// after sending ("^", "-") and truncates those marked "#". Plain entries are
// never deleted: those files are only sent, not owned by the outbound.
func deleteQueue(w http.ResponseWriter, r *http.Request, cfg *config.Config, target *ftn.FidoAddress) {
	flows := binkp.FindFlowFiles(cfg, target)
	deleteFiles := r.URL.Query().Get("delete_files") == "true"
	netmail := binkp.FindNetmail(cfg, target)
	if len(flows) == 0 && (!deleteFiles || len(netmail) == 0) {
		writeError(w, http.StatusNotFound, "nothing to delete for this node")
		return
	}

	if deleteFiles {
		for _, f := range binkp.ListQueuedFiles(cfg, target) {
			if f.Missing {
				continue
			}
			switch f.After {
			case "delete":
				if err := os.Remove(f.Path); err == nil {
					log.Println(logutil.Info("API: Deleted %s", f.Path))
				}
			case "truncate":
				if err := os.Truncate(f.Path, 0); err == nil {
					log.Println(logutil.Info("API: Truncated %s", f.Path))
				}
			}
		}
	}

	for _, flow := range flows {
		os.Remove(flow.Path)
	}
	log.Println(logutil.Info("API: Deleted queue for %s", target))
	scheduler.TriggerScan("queue changed via API")
	writeOK(w, "Poll deleted")
}

func handleNodelist(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	addrStr := strings.TrimPrefix(r.URL.Path, "/api/nodelist/")
	if addrStr == "" {
		writeError(w, http.StatusBadRequest, "address required")
		return
	}

	node, err := scheduler.GetNode(addrStr)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("node not found: %v", err))
		return
	}

	response := struct {
		Address  string   `json:"address"`
		Name     string   `json:"name"`
		Sysop    string   `json:"sysop"`
		Location string   `json:"location"`
		Flags    []string `json:"flags"`
		Phone    string   `json:"phone"`
		DNS      string   `json:"dns"`
		DNSRoot  string   `json:"dns_root"`
	}{
		Address:  node.Address.String(),
		Name:     node.Name,
		Sysop:    node.Sysop,
		Location: node.Location,
		Flags:    node.Flags,
		Phone:    node.Phone,
	}

	if !cfg.DisableDNS {
		response.DNSRoot = cfg.DNSRoot
		if host, port, ok := scheduler.LookupBinkpNet(&node.Address, cfg.DNSRoot); ok {
			response.DNS = fmt.Sprintf("%s:%d", host, port)
		}
	} else {
		response.DNSRoot = "Disabled"
	}

	writeJSON(w, http.StatusOK, response)
}

func handleControl(w http.ResponseWriter, r *http.Request, cfg *config.Config, reloadFunc func()) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "only POST is allowed")
		return
	}

	var reqBody struct {
		Action    string `json:"action"`
		Address   string `json:"address"`
		Normal    bool   `json:"normal"`
		Flavor    string `json:"flavor"`
		Command   string `json:"command"`
		Suspended bool   `json:"suspended"`
		Job       string `json:"job"`
	}

	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	switch reqBody.Action {
	case "force_scan":
		scheduler.TriggerScan("API request")
		writeOK(w, "Outbound scan triggered")
	case "reload_config":
		if reloadFunc == nil {
			writeError(w, http.StatusInternalServerError, "reload function not available")
			return
		}
		reloadFunc()
		writeOK(w, "Config reload triggered")
	case "mute":
		monitor.SetMuted(true)
		log.Println(logutil.Warn("System muted via API"))
		writeOK(w, "System muted")
	case "unmute":
		monitor.SetMuted(false)
		log.Println(logutil.Info("System unmuted via API"))
		writeOK(w, "System unmuted")
	case "call_now":
		target, err := ftn.ParseFidoAddress(reqBody.Address, cfg.ParsedAddress.Zone)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid address: %v", err))
			return
		}
		if monitor.IsMuted() {
			writeError(w, http.StatusConflict, "the mailer is muted; unmute it first")
			return
		}
		if monitor.IsNodeActive(target.String()) {
			writeError(w, http.StatusConflict, "a session with this node is already running")
			return
		}
		if err := scheduler.CallNow(cfg, target); err != nil {
			if errors.Is(err, scheduler.ErrSuspended) {
				writeError(w, http.StatusConflict, "the node is suspended; resume it first")
				return
			}
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		log.Println(logutil.Info("API: Call to %s requested", target))
		writeOK(w, fmt.Sprintf("Calling %s", target))
	case "forget_tls":
		target, err := ftn.ParseFidoAddress(reqBody.Address, cfg.ParsedAddress.Zone)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid address: %v", err))
			return
		}
		forgot, err := binkp.ForgetTLS(cfg, target.String())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !forgot {
			writeOK(w, fmt.Sprintf("Nothing known about TLS for %s", target))
			return
		}
		log.Println(logutil.Info("API: forgot the TLS port and certificate of %s", target))
		writeOK(w, fmt.Sprintf("Forgot TLS for %s", target))
	case "queue_poll":
		if reqBody.Address == "" {
			writeError(w, http.StatusBadRequest, "address is required for queue_poll")
			return
		}
		target, err := ftn.ParseFidoAddress(reqBody.Address, cfg.ParsedAddress.Zone)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid address: %v", err))
			return
		}
		flavor := reqBody.Flavor
		if flavor == "" {
			if reqBody.Normal {
				flavor = "normal"
			} else {
				flavor = "crash"
			}
		}

		if reqBody.Suspended {
			hldPath, err := scheduler.GetHoldFilePath(cfg, target)
			if err != nil {
				writeError(w, http.StatusInternalServerError, fmt.Sprintf("could not get hold file path: %v", err))
				return
			}
			if err := scheduler.CreateHoldFile(hldPath, "suspended via API"); err != nil {
				writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to create hold file: %v", err))
				return
			}
		}

		pollPath, err := scheduler.GetPollFilePath(cfg, target, flavor)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("could not get poll file path: %v", err))
			return
		}
		// Never truncate an existing flow file: it may list files to send.
		f, err := os.OpenFile(pollPath, os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to create poll file: %v", err))
			return
		}
		f.Close()
		log.Println(logutil.Warn("Poll (%s) for %s queued via API", flavor, target))
		scheduler.TriggerScan("poll queued via API")
		writeOK(w, fmt.Sprintf("Poll queued for %s", target))
	case "toss":
		if err := jobs.Request(config.TossJob, "API"); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeOK(w, "Toss requested")
	case "run":
		if reqBody.Job == "" {
			writeError(w, http.StatusBadRequest, "job is required for run")
			return
		}
		if err := jobs.Request(reqBody.Job, "API"); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeOK(w, fmt.Sprintf("Job %s requested", reqBody.Job))
	case "run_task":
		if reqBody.Command == "" {
			writeError(w, http.StatusBadRequest, "command is required for run_task")
			return
		}
		for _, task := range cfg.Tasks {
			if task.Command == reqBody.Command {
				log.Println(logutil.Warn("Executing task '%s' via API", task.Command))
				cmd := exec.Command("sh", "-c", task.Command)
				if output, err := cmd.CombinedOutput(); err != nil {
					log.Println(logutil.Error("API-triggered task execution failed: %v\nOutput: %s", err, string(output)))
					writeError(w, http.StatusInternalServerError, fmt.Sprintf("task execution failed: %v", err))
					return
				}
				writeOK(w, fmt.Sprintf("Task '%s' executed", task.Command))
				return
			}
		}
		writeError(w, http.StatusNotFound, fmt.Sprintf("task with command '%s' not found in config", reqBody.Command))
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown action: %s", reqBody.Action))
	}
}
