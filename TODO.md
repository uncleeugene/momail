# TODO: momail

Planned work, then smaller open ends, then what is done (kept for its
decisions). Other programs of the suite keep their own TODO. Trying
things on the live node: monode's TODO.

## Open

- **Refuse plain sessions from links that call over TLS.** Today
  a link that calls in over TLS can still call (or be impersonated) plain
  at 24554, and momail hands it its mail unencrypted: TLS on calls out is
  never downgraded, on calls in it is. To do:
  - Remember, per link, that it called in over TLS in a password-checked
    session (`momail-tls.json`, next to the learned port and pin).
  - From then on refuse a plain incoming session from that address, once
    it gives its address (M_ADR), before any files: "call over TLS on
    port N" in M_ERR and the log. A per-link setting too, for links
    configured to call over TLS (`tls_incoming: required`), and `off`
    to never refuse.
  - No lock-out: momail's first M_NUL already announces `BINKPS:<port>`
    before the refusal, so a momail that forgot our TLS learns it again
    and calls over TLS next time. binkd and other mailers never call in
    over TLS, so they are never refused unless configured.
  - Dashboard: show "calls in over TLS" in the TLS column; Forget TLS
    forgets it too.
  - Tests with two momails: TLS call in, then a plain one refused, then
    the caller recovering by itself.
- **The OpenAPI description and client** (`openapi.yaml`,
  `openapi/`): the client lacks the `toss` and `run` actions,
  `/api/stream`, the tosser's and the jobs' status, and TLS (the
  sessions' and links' `tls`, `forget_tls`; these are in `openapi.yaml`
  since #21). Update the rest of the description, then regenerate
  (`openapi-generator` is not installed on the Mac).
- **How long the session history is kept.** `sessions.jsonl`
  keeps 90 days (`HistoryKeepDays`), fixed. The old `session.log` kept
  everything until it rotated, so a look further back than 90 days in
  `analyze_logs.py` is no longer possible. A setting, if that is wanted.
- **Live transfer progress.** `/api/stream` sends session start and end
  only; moread's Mailer dialog polls `/api/mailer` every 2 seconds for the
  file being moved. A progress event on the stream would replace the
  polling (moread's TODO has its side).
- **Releases are built by hand** (the zips) while GitHub Actions is locked
  by a billing issue on the account; the release workflow fails on every
  tag until it is sorted out in GitHub's settings.

## Someday: momail with modems (EMSI, ZModem, Hydra)

Old-style sessions, for fun: first with telnet nodes over TCP, then a real
modem.

1. **A session that is not BinkP.** Today a session is BinkP over TCP.
   Separate the two: the outbound queue, flavors, polls, triggers, jobs,
   history and dashboard stay as they are; a session type speaks a
   protocol over a transport (TCP or serial).
2. **EMSI handshake** (FSC-0056): addresses, password, capabilities.
   Mostly text, the easy part. FTS-0001/YooHoo only if someone asks.
3. **ZModem / ZedZap** (CRC-32, escaping, resume from an offset): the
   minimum everyone speaks, and most of the work.
4. **Over TCP first:** nodes with `ITN` (telnet) or `IFC` (raw ifcico,
   port 60179) in the nodelist take EMSI and ZModem over TCP. Real
   old-style sessions with no hardware.
5. **Serial and a Hayes modem:** open the port, `ATZ`, `ATDT...`, wait for
   `CONNECT 33600`, hang up when DCD drops; answer calls with `ATA`.
   Small code, many modem quirks.
6. **Hydra** (both directions at once): what serious nodes used. A second,
   larger protocol.
7. **The scheduler and the nodelist:**
   - phone numbers and modem flags (`V34`, `V32B`, `ZYX`);
   - online hours (`CM`, `Txy`) and Zone Mail Hour;
   - dialing rules (nodelist numbers to what is dialed here);
   - choosing per node: BinkP with `IBN`, else EMSI over TCP with `ITN`,
     else dial when it has a phone number and a modem is configured.

Testing with no phone line: `tcpser` emulates a Hayes modem over TCP;
peers can be mbcico, ifcico, or BinkleyTerm in DOSBox (which emulates a
modem too). With hardware: an analog phone adapter on a VoIP line and two
USB modems; 9600-14400 bps is realistic over VoIP.

Estimate: EMSI and ZModem over TCP, a few sessions; serial and Hayes, one
or two more; Hydra, a few; the scheduler and nodelist side, one or two.

## Done

### analyze_logs.py reads the configuration (0.8.5-alpha)

`-c` takes momail's config.yaml or the node's node.yaml and finds the
session history as momail does (session_history, or sessions.jsonl beside
log_file; in node.yaml, the mailer section). Without -c or a file it looks
where momail does, then falls back to ./run/logs/sessions.jsonl.

### Release builds for linux/arm64

The release workflow builds linux/arm64 too (PR #24), as the other programs
do; 0.8.3-alpha got its zip by hand, built from the tag the same way.
Released as 0.8.4-alpha (same code). Its zips were built by hand from
the tag: Actions would not start (the account is locked for billing).
monode still builds 0.8.3-alpha.

### The `bbs` section (node configuration 1.1, momail 0.8.3-alpha)

momail accepts avocado's `bbs` section in `node.yaml` and leaves it alone
(motoss's spec, 3.4). Released with momail
0.8.3-alpha, motoss 0.4.2 and moread 0.6.4; monode builds them.

### `tls_announce_port` (momail 0.8.2-alpha)

- The TLS port momail announces, for one reached at another number (a
  port mapping, a router forwarding 443); `-1` announces nothing (momail
  still answers TLS, other momails call it plain unless told). Default
  0: `tls_port`. The start-up log says what is announced. momail #22.
- monode: in `node.reference.yaml` and its README (with Forget TLS), and
  loaded by its test.

### TLS on the dashboard's Links tab (momail 0.8.1-alpha)

- A TLS column: Learned / Pinned / Verified with the port and the
  pinned certificate (full fingerprint and dates on hover), or plain,
  off; an unreadable `momail-tls.json` shows why.
- **Forget TLS** (confirmed) forgets the announced port and the pin: an
  auto link is called plain until it announces again, and the next TLS
  call pins its new certificate. API: `tls` in `/api/links`, the
  `forget_tls` control action. An unreadable state file is never
  overwritten.
- The state file is re-read when its size changes too, and no longer
  writes zero dates. momail #21, released as 0.8.1-alpha.

### BinkP over TLS (momail 0.8.0-alpha)

- binkps: `tls_port` (24553) answers TLS from the first byte, as BinkIT,
  Mystic and NetBBS do (research 2026-12-06: no standard, no agreed
  nodelist flag or SRV record; STARTTLS-style upgrades argued against);
  `tls_cert`/`tls_key` or a self-signed pair momail makes next to
  log_file.
- Per link `tls`: auto (default), pinned, verified, off; `tls_port` per
  link, `host` stays the plain address.
- momail's announcement: `BINKPS:<port>` in every session's OPT line.
  binkd's OPT parser skips words it does not know, silently (read in its
  protocol.c). A password-checked session teaches the port; the link is
  then called over TLS only, pinned on the first TLS call, never plain
  again (`tls: off` undoes it). Ports and pins in `momail-tls.json`,
  re-read when edited (remove a pin to accept a new certificate).
- TLS shown in the session summary, history and dashboard.
- Tested between two momails over real sockets, race detector clean.
  Open ends: monode's "Try on the node", and "Refuse plain sessions from
  links that call over TLS" above.

### Over Tor and I2P (momail 0.7.0-alpha)

- Calls to `.onion` / `.i2p` hosts go through `tor_proxy` / `i2p_proxy`
  (SOCKS5, the proxy resolves the name); a link's `proxy` (tor, i2p, none,
  host:port) overrides; `proxy_dial_timeout` (120 s). Checked at load.
  `golang.org/x/net` pinned at v0.47.0 to keep Go 1.25.6.
- monode: `tor` and `i2pd` containers as compose profiles sharing
  momail's network (SOCKS on 127.0.0.1; hidden service / server tunnel
  forwarding 24554 to momail); README section.
- Not tried with real Tor or I2P yet: monode's "Try on the node".

### Logs (0.6.2-alpha)

- momail creates its log folders, so a fresh data folder needs no
  `mkdir logs`.
- `session_log` is no longer written. Sessions go to the main log (a
  `SESSION` line) and to `session_history` (`sessions.jsonl`, 90 days,
  with failure reasons). `analyze_logs.py` reads that file and still
  accepts an old `session.log`. An old `session_log` setting only fills a
  new history once, and momail warns that the key is no longer used.

### Jobs: the API and the semaphores meet

Released in momail 0.6.0-alpha (the dashboard's panel in 0.6.1-alpha) and
moread 0.5.0; documented in `node.reference.yaml` (now in monode).

- **Named jobs** (momail `jobs:`): commands momail runs the way it runs the
  tosser (one at a time, requests during a run fold into one more,
  `after_session`), each run with its exit code and last lines of output
  in `/api/status` and on `/api/stream` (`job_started`, `job_finished`).
  The tosser is the job `toss`; `tosser:` is the short way to write it.
- **Started from anywhere:** the API (`run` with `job`), moread's Mailer
  dialog (Run buttons, a toast when it ends), and semaphores, tasks and
  triggers (`run: NAME`; `toss: true` = `run: toss`).
- **momail's dashboard** has a Jobs panel too (momail#15): state, last
  run, output, Run buttons. Its warning banners can now be closed until
  the page is reloaded (nothing is stored).
- **Actions** the other way round: a semaphore, task or trigger can do what
  the API does with `action:` (`call`, `poll ADDRESS [flavor]`, `scan`,
  `mute`, `unmute`, `reload`).

Decisions:

- Each semaphore, task or trigger does exactly one of `command`, `run` or
  `action`; momail refuses a config with none or several.
- Jobs have names rather than being addressed by command, so the API never
  runs arbitrary commands: only what `jobs:` lists.
