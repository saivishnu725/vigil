001: module init

use "cmd/<name>/" for binaries and "internal/" for all logic

002: checks line up with the clock

a monitor checked every minute runs on every whole minute in every region,
so the results from all regions for the same minute can be compared (one
"round"). a failed check is retried 3 times, 2s apart, before it counts.

003: ping uses golang.org/x/net/icmp

it tries an unprivileged ping socket first (linux: net.ipv4.ping_group_range)
and falls back to a raw socket, which needs root or CAP_NET_RAW. IPv4 only.
