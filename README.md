# MoMail

**A Modern, Lightweight FidoNet Technology Network (FTN) Mailer written in Go.**

> ⚠️ **EARLY ALPHA WARNING** ⚠️
>
> This software is currently in **Early Alpha**. It is under active development. While it is functional, it may and it will contain bugs, incomplete features, or breaking changes.
>
> **Do not use this in a production environment without proper backups and monitoring.**

## Overview

MoMail is a fresh take on the classic FTN mailer, designed for the modern age. Built with Go, it offers a single-binary deployment, low resource usage, and a built-in web dashboard for easy monitoring. It implements the BinkP protocol to exchange mail packets and files with other nodes in FidoNet and compatible networks.

![console screeenshot](screenshots/console.png)

## Key Features

*   **Modern Core:** Written in pure Go (Golang) for performance and portability.
*   **BinkP 1.0 Support:** Full implementation of the BinkP protocol, including CRAM-MD5 authentication. (Not fully completed yet)
*   **Smart Routing:**
    *   Standard Binkley-style outbound directory structure (BSO).
    *   Supports 4D addressing (Zone:Net/Node.Point).
    *   Automatic outbound scanning using file system notifications.
*   **BinkP over TLS (binkps):** with `tls_port` (24553 by convention), momail answers TLS from the first byte, as BinkIT, Mystic and NetBBS do, with a certificate you give or a self-signed one it makes. Calls use TLS per link (`tls: pinned` or `verified`). momail also announces its TLS port in every session: a momail calling it learns that, calls it over TLS from then on, pins its certificate and never falls back to plain. Behind a port mapping, `tls_announce_port` says which port others reach (`-1` announces none). Other mailers ignore the announcement. Sessions show their TLS in the dashboard and the session history; the Links tab shows how each link is called, its pinned certificate, and a **Forget TLS** button for a link whose certificate changed.
*   **Tor and I2P:** calls to `.onion` and `.i2p` hosts go through Tor's or i2pd's SOCKS proxy (`tor_proxy`, `i2p_proxy`), and any link can be sent through one (`proxy`). The proxy resolves the name, so nothing is looked up locally. To be called over Tor or I2P, point a hidden service or an i2pd server tunnel at momail's BinkP port.
*   **Flexible Lookup:**
    *   DNS-based address resolution (binkp.net).
    *   Legacy Nodelist support (compiles and uses raw nodelists).
*   **Automation & Scripting:**
    *   **Cron Scheduler:** Built-in cron-like scheduler to run maintenance scripts or polls.
    *   **File Triggers:** Execute external commands automatically when specific files (like `*.pkt` or `*.tic`) are received.
    *   **Semaphores:** Run a command when another program creates a file, as BinkleyTerm-style mailers did. An editor such as moread asks for its mail to be scanned and sent this way, and it goes out at once.
    *   **Jobs:** named commands (`jobs`) that semaphores, tasks, triggers, the API (`run`) and moread's Run buttons start by name, one run at a time, with the result announced. Semaphores, tasks and triggers can also do momail's own actions (`call`, `poll`, `scan`, `mute`, `unmute`, `reload`) without a shell command.
    *   **Tosser as one job:** momail runs the tosser (e.g. `motoss toss --json scan`) after sessions that brought files, and when a semaphore, a task or the API asks. Requests during a run fold into one more run. With motoss's `--json` report, momail knows what each run did.
    *   **Event stream for programs:** `GET /api/stream` (Server-Sent Events) announces sessions starting and ending and the tosser's runs, so an editor such as moread can show "Tossing… → Calling 2:5083/444… → Sent".
*   **Observability:**
    *   **Web Dashboard:** A beautiful, real-time web interface to monitor active sessions, traffic, and queues.
    *   **Live Logs:** WebSocket-based log streaming directly to your browser.
    *   **HTTP API:** Full control over the mailer via a RESTful API.
*   **Security:**
    *   Secure/Insecure inbound separation.
    *   Option to refuse unauthenticated traffic.
*   **Easy Deployment:**
    *   Docker-ready (Dockerfile included).
    *   Single YAML configuration file.

## Getting Started

### Prerequisites

*   Go 1.25.6 or higher (if building from source)
*   A valid FidoNet address and uplink.

### Installation

1.  **Get the binary.** Download a zip for your system from the
    [releases](https://github.com/uncleeugene/momail/releases), or install
    with Go:
    ```bash
    go install github.com/uncleeugene/momail@latest
    ```
    Or build from a clone:
    ```bash
    git clone https://github.com/uncleeugene/momail.git
    cd momail
    go build -o momail .
    ```

2.  **Configure:**
    Copy the distribution config (`config.yaml.dist`, in the zips and the
    clone) and edit it with your details.
    ```bash
    mkdir -p run/config run/logs run/inbound run/outbound
    cp config.yaml.dist run/config/config.yaml
    nano run/config/config.yaml
    ```

3.  **Run:**
    ```bash
    ./momail -c run/config/config.yaml
    ```

### One configuration for the node

A node that runs momail with motoss (tosser) and moread (reader) can keep one file for all three, `node.yaml`, instead of three that repeat each other. The format is described in motoss's [node configuration spec](https://github.com/uncleeugene/motoss/blob/main/docs/node-config-spec.md), with examples for a node and a point and every setting of the three programs, with how they work together, in [monode](https://github.com/uncleeugene/monode) (which also runs such a node in Docker); `motoss node-config` writes it from the files you have. momail reads:

*   `node` (address, name, sysop, location) and `paths` (inbounds, the outbound root, nodelists);
*   the links that have a `mailer` block (`host`, `working_time`, …; `password` is shared with motoss unless the block sets its own);
*   the `mailer` section: everything else of `config.yaml`.

With a `tosser` in the mailer section, momail fills in what the file already says: the tosser's command (`motoss toss --json -c <this file> scan`) and a semaphore on moread's poke flag (`<paths.flags>/moread.poke`). Typos in momail's parts are reported with their line in `node.yaml`. With `-w`, momail reloads only when its own parts change, so motoss writing areafix subscriptions to the file does not restart the mailer.

Without `-c`, momail looks for `$MOMAIL_CONFIG`, `$FTN_CONFIG`, `./config.yaml`, `~/.config/ftn/node.yaml` and `/etc/ftn/node.yaml`, in that order, and logs which it uses.

### Usage
#### Command line interface

MoMail can be run as a daemon to handle mail continuously, or as a one-off command for specific tasks.

*   **Run as a daemon:**
    ```bash
    # The -w flag enables automatic config reloading on change.
    ./momail -c ./run/config/config.yaml -w
    ```

*   **Poll a node immediately (dials the node right away):**
    ```bash
    ./momail -p 2:5020/828
    ```

*   **Queue a poll (creates a flow file for the scheduler to pick up):**
    ```bash
    # Normal poll (.flo)
    ./momail -q 2:5020/828
    # Crash poll (.clo, highest priority)
    ./momail -q 2:5020/828 --crash
    ```

#### Dashboard
MoMail includes a real-time web dashboard for monitoring sessions, queues, and logs.

![dashboard screenshot](screenshots/dashboard.png)

1.  **Open in Browser:** `http://localhost:8080/dashboard`
2.  **Authentication:** If you set an `api_token` in `config.yaml`, the dashboard asks for it once and keeps it in a cookie. (Old `?token=` links still work: the token is moved into the cookie and removed from the address bar.)

The dashboard allows you to:
*   **Watch sessions live:** progress, transfer speed and time left for the file in progress. Every finished session shows why it failed (e.g. `remote did not present called address`), whether it was password-protected, and the files and bytes moved.
*   **Browse the session history:** filter it by node or by failures. It is kept for 90 days in `session_history` (by default `sessions.jsonl` next to the log file) and survives restarts.
*   **Manage the outbound queue:**
    *   *Call now* calls a node without waiting for the next scan.
    *   Each node can be expanded to list the files queued for it.
    *   Flavors and suspensions can be changed.
    *   Suspended nodes show why and until when.
*   **Run jobs:** the tosser and the `jobs` from the config, each with its state (running, queued), its last run (done or failed, why it ran, what a toss stored and sent, and the command's last lines of output) and a *Run* button. A toast tells you how a run you started ended.
*   **Review your links:** the last success and last failure of every link in the config, and whether its sessions are secure.
*   **Keep an eye on the system:** files waiting in inbound (a warning when the tosser seems to be stopped), partial transfers kept for resume (they can be deleted), disk space and nodelist age. Problems also show as a banner at the top; × closes one until the page is reloaded (it comes back sooner if it gets worse).
*   **Read traffic charts:** bytes and sessions per day for the last 7, 30 or 90 days, with a table view.
*   **Follow the live log:** pause it, filter by level, search, and download it.
*   **Control the mailer:** rescan, mute, reload the configuration. Dark mode follows the system and can be switched.

**Statistics in a terminal.** `analyze_logs.py` (in the release zips) prints the last day's sessions from the session history: totals, traffic per link, why sessions failed, and a timeline. `python3 analyze_logs.py -c /etc/ftn/node.yaml --hours 48` finds the history the way momail does: from `session_history`, or `sessions.jsonl` beside `log_file`, in momail's own `config.yaml` or the node's `node.yaml`. Without `-c` it looks where momail looks (`MOMAIL_CONFIG`, `FTN_CONFIG`, `config.yaml` here, `~/.config/ftn/node.yaml`, `/etc/ftn/node.yaml`), and a file can also be named: `python3 analyze_logs.py run/logs/sessions.jsonl`. It also reads the old `session.log`.

**Security.** Without an `api_token`, the API and dashboard only listen on `127.0.0.1` and only answer requests addressed to `localhost`. That protects them against other web sites (cross-site requests, DNS rebinding). To reach the dashboard from another machine, set an `api_token`. With a token, the API listens on all interfaces; `api_listen` overrides the address either way. Requests that change anything must be JSON and come from the dashboard's own origin.

### Docker Support

MoMail is designed to run in a container.

```bash
# Build the image
docker build -t momail .
   ```
#### Run the container (mounting your run directory)
```bash
docker run -d \
  -p 24554:24554 \
  -p 127.0.0.1:8080:8080 \
  -e MOMAIL_API_LISTEN=0.0.0.0 \
  -v $(pwd)/run:/app/run \
  --name momail \
  momail
  ```

`MOMAIL_API_LISTEN=0.0.0.0` lets the dashboard listen inside the container, and `127.0.0.1:8080:8080` keeps it reachable from this machine only. To open it to the network, set an `api_token` in `config.yaml` and publish the port as `8080:8080`. `docker-compose.yaml` is set up the same way.

## Cross-Platform Notes

MoMail is designed to be cross-platform and runs on Linux, macOS, and Windows.

However, when defining `command` for `triggers`, `tasks` or `semaphores` in your `config.yaml`, be aware that these commands are executed by the operating system's default shell.

*   On **Linux/macOS** and other Unix-like systems, commands are executed via `sh -c "..."`.
*   On **Windows**, commands are executed via `cmd /C "..."`.

You must write your commands to be compatible with the target operating system's shell. For example, a simple file copy would be `cp source dest` on Linux but `copy source dest` on Windows.

For convenience, the `{file}` placeholder in trigger commands will always have its path separators converted to forward slashes (`/`), which is compatible with both `sh` and modern `cmd.exe`/PowerShell.

### Configuration Reloading

MoMail supports reloading its configuration without restarting the daemon. The method depends on your operating system.

*   On **Linux/macOS**, you can send the `SIGHUP` signal to the `momail` process to trigger a configuration reload.
    ```bash
    pkill -HUP momail
    ```

*   On **Windows**, signals like `SIGHUP` are not available. You can trigger a reload in two ways:
    1.  **File Watching:** If you start the daemon with the `-w` or `--watch-config` flag, it will automatically reload when `config.yaml` is saved.
    2.  **API Call:** You can send a request to the built-in HTTP API. This is useful for scripting or manual reloads. You can use `curl` (included in modern Windows) or PowerShell.

        **Using `curl` (from Command Prompt):**
        ```cmd
        curl -X POST http://localhost:8080/api/control -H "Content-Type: application/json" -d "{\"action\": \"reload_config\"}"
        ```

        If you have set an `api_token` in your config, you must provide it as a Bearer token in the header:
        ```cmd
        curl -X POST http://localhost:8080/api/control -H "Authorization: Bearer YOUR_SECRET_TOKEN" -H "Content-Type: application/json" -d "{\"action\": \"reload_config\"}"
        ```

        **Using PowerShell:**
        ```powershell
        Invoke-RestMethod -Uri http://localhost:8080/api/control -Method Post -Body '{"action": "reload_config"}' -ContentType 'application/json'
        # With an API token:
        # Invoke-RestMethod -Uri http://localhost:8080/api/control -Method Post -Body '{"action": "reload_config"}' -ContentType 'application/json' -Headers @{"Authorization"="Bearer YOUR_SECRET_TOKEN"}
        ```
