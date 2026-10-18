001: module init

use "cmd/<name>/" for binaries and "internal/" for all logic

002: checks line up with the clock

a monitor checked every minute runs on every whole minute in every region,
so the results from all regions for the same minute can be compared (one
"round"). a failed check is retried 3 times, 2s apart, before it counts.

003: ping uses golang.org/x/net/icmp

it tries an unprivileged ping socket first (linux: net.ipv4.ping_group_range)
and falls back to a raw socket, which needs root or CAP_NET_RAW. IPv4 only.

004: SQLite through modernc.org/sqlite

one file holds all settings and history, so a restart loses nothing. the
driver is pure Go (no cgo). schema changes are numbered .sql files in
internal/store/migrations, applied once each in order. times are stored as
unix seconds.

005: regions join with a code, then wait for approval

adding a region in the portal gives a one-time join code. the probe swaps it
for a permanent key (only its hash is stored) and the region is "pending"
until someone approves it. only "active" regions get monitors and vote;
retiring a region stops its votes at once.

006: voting

a round is checked_at / interval. the server waits one interval (longer for
slow checks with retries) before counting a round. regions that did not
report are left out. down = failures >= quorum (default: majority of the
regions that voted), degraded = some failures, up = none. a new state must
be seen "confirmations" rounds in a row (default 2) before it sticks.

007: probe self-check

before a failure is reported the probe dials a few public resolvers
(1.1.1.1, 8.8.8.8, 9.9.9.9 on port 443). if none answer the probe itself is
offline, so the failure is dropped and the heartbeat says "unhealthy".
