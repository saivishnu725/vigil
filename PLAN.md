# vigil — Requirements

## Context
The user is building vigil, a multi-region uptime monitor, to learn Go. They asked for the requirements written the way a customer would state them: what the system must do, with no tech stack, endpoints or implementation details. The project folder is still empty. This list becomes the backlog the user works through, writing the code themselves (mentor mode).

---

## 1. Accounts and access
1. I can sign up, log in and log out of the portal.
2. Only I (and people I invite) can see or change my monitors.
3. I can reset my password if I forget it.

## 2. Monitors (the things being watched)
4. I can add a website or service to watch by giving its address and a friendly name.
5. I can choose what kind of check it is: a web page, an open port, a domain name lookup, or a basic reachability ping.
6. For a web page, I can say what counts as healthy: the expected response code, a word or phrase that must appear on the page, and the longest acceptable response time.
7. I can choose how often each monitor is checked.
8. I can edit, pause, resume and delete a monitor.
9. I am warned before my site's security certificate expires.

## 3. Regions (where checks run from)
10. I can add a checking location (region) through the portal and give it a name like "Mumbai" or "Frankfurt."
11. A new location joins only after I approve it; strangers can't add locations or send fake results.
12. I can see every location's status: online, offline, or unhealthy.
13. I can retire a location and it stops counting immediately.
14. I can choose which locations check each monitor (all of them by default).

## 4. Deciding if something is down (the voting)
15. A site is marked down only when enough locations agree, not when a single location has a problem.
16. I can set how many locations must agree, such as "2 of 3" or "a majority."
17. A location must retry a failed check a few times before it reports a failure.
18. A location that can't reach the internet itself must not vote, so its own problems don't look like my site's problems.
19. Locations that don't report in time are ignored for that round instead of being counted as "down."
20. Besides up and down, there is a "degraded" state for when only some locations see a problem.
21. The status doesn't flip back and forth on brief blips; a change must be confirmed several times in a row.
22. I can see which locations saw the problem, for example "down from Asia only."

## 5. Alerts
23. I am notified when a monitor goes down and again when it recovers.
24. I am not spammed: one alert per state change, not one per check.
25. I can choose where alerts go: email, chat apps, or a custom notification address.
26. I can set different alert destinations for different monitors.
27. I can schedule maintenance windows during which no alerts are sent.
28. I can send a test alert to confirm my setup works.

## 6. History and reporting
29. I can see each monitor's current status at a glance on a dashboard.
30. I can see past incidents: when they started, when they ended, how long they lasted, and which locations were affected.
31. I can see uptime percentage over the last day, week, month and year.
32. I can see response times over time, broken down by location.
33. Old detailed data is summarized after a while so storage doesn't grow forever, but long-term uptime numbers are kept.

## 7. Reliability of the monitor itself
34. If the central system that collects votes stops working, I still find out.
35. If a location goes offline, I am told, separately from my site alerts.
36. Restarting any part of the system doesn't lose my settings or history.

## 8. Nice to have (later)
37. A public status page I can share with my users, showing current status and recent incidents.
38. I can group monitors (for example "Production" and "Staging").
39. I can export my uptime history.
40. I can invite teammates with view-only or edit access.

---

## Suggested build order (learning path)
- **Milestone 1:** one location checks one web page on a schedule and prints the result (reqs 4, 6, 7, 17).
- **Milestone 2:** several locations report to a central collector that votes (10–11, 15–16, 19, 22).
- **Milestone 3:** states, flap protection and probe self-checks (18, 20, 21).
- **Milestone 4:** alerts (23–28).
- **Milestone 5:** portal, accounts and dashboard (1–3, 8, 12–14, 29).
- **Milestone 6:** history, uptime %, certificates and self-monitoring (9, 30–36).
- **Milestone 7:** nice-to-haves.

## Verification
Each requirement is a testable statement. When a milestone is done, the user demonstrates every requirement it covers (for example: block one location's network and confirm the site is *not* marked down).
