# Decisions

## Layout

```
cmd/vigil-server   server entry point
cmd/vigil-probe    probe entry point
internal/check     the checks: http, tcp, dns, ping
internal/probe     scheduler, server client and self-check used by the probe
internal/api       JSON messages shared by probe and server
internal/vote      quorum voting and flap protection (pure logic)
internal/alert     email, Slack, Discord and webhook delivery
internal/auth      tokens and password hashing
internal/store     SQLite storage and migrations
internal/server    HTTP handlers, portal templates and background jobs
```

## Notes

#### 001: module init

use "cmd/<name>/" for binaries and "internal/" for all logic

#### 002: checks line up with the clock

a monitor checked every minute runs on every whole minute in every region,
so the results from all regions for the same minute can be compared (one
"round"). a failed check is retried 3 times, 2s apart, before it counts.

#### 003: ping uses golang.org/x/net/icmp

it tries an unprivileged ping socket first (linux: net.ipv4.ping_group_range)
and falls back to a raw socket, which needs root or CAP_NET_RAW. IPv4 only.

#### 004: SQLite through modernc.org/sqlite

one file holds all settings and history, so a restart loses nothing. the
driver is pure Go (no cgo). schema changes are numbered .sql files in
internal/store/migrations, applied once each in order. times are stored as
unix seconds.

#### 005: regions join with a code, then wait for approval

adding a region in the portal gives a one-time join code. the probe swaps it
for a permanent key (only its hash is stored) and the region is "pending"
until someone approves it. only "active" regions get monitors and vote;
retiring a region stops its votes at once.

#### 006: voting

a round is checked_at / interval. the server waits one interval (longer for
slow checks with retries) before counting a round. regions that did not
report are left out. down = failures >= quorum (default: majority of the
regions that voted), degraded = some failures, up = none. a new state must
be seen "confirmations" rounds in a row (default 2) before it sticks.

#### 007: probe self-check

before a failure is reported the probe dials a few public resolvers
(1.1.1.1, 8.8.8.8, 9.9.9.9 on port 443). if none answer the probe itself is
offline, so the failure is dropped and the heartbeat says "unhealthy".

#### 008: alerts

one alert per confirmed state change (never per check). the first state of
a new monitor sends nothing. email goes through SMTP (password from
VIGIL_SMTP_PASSWORD); without -smtp-host emails are only logged. slack and
discord use incoming webhooks; "webhook" POSTs the alert.Message as JSON.
during a maintenance window states and incidents are still recorded, only
the alerts are skipped.

#### 009: portal

server-rendered html/template pages, no JavaScript framework. sessions are
random tokens in an HttpOnly cookie (only the hash is stored). passwords use
bcrypt. CSRF protection is net/http's CrossOriginProtection. every user
belongs to one org; roles are owner, editor and viewer.

#### 010: history

raw results are kept 7 days. every decided round is counted in
uptime_hourly and every healthy response time in latency_hourly; those are
kept forever, so long-term uptime survives the pruning. uptime counts
degraded rounds as available.

#### 011: watching vigil itself

the server cannot report its own death, so: -heartbeat-url pings an outside
dead man's switch every minute, /healthz answers load balancers, and each
probe can alert a chat/webhook URL directly (-fallback-url) when the server
is unreachable for 5 minutes. offline regions alert every channel of the
org, separately from monitor alerts.

#### 012: checks a probe cannot run abstain

some hosts (e.g. Heroku dynos) block ICMP, so their probes cannot ping at
all. counting that as "down" is wrong: with one probe that can ping and two
that cannot, the two broken probes are a majority (006) and every ping
monitor would be down for good. so when a probe cannot open any ICMP socket
it sends the result marked "unsupported", and the server leaves that region
out of the vote, like a region that did not report: not a failure, and not
part of the quorum. only a failed socket open counts; DNS errors, timeouts
and unreachable hosts are still failures. the socket is opened before the
DNS lookup, so a probe that cannot ping abstains on every target. if every
region that reported abstained, nobody checked the monitor, so it goes back
to unknown (no alert) instead of keeping its old state. the portal shows
which regions can't run which checks. the JSON field is optional: an old
probe never sends it and an old server ignores it, so either side can be
upgraded first, but abstaining needs both upgraded.
