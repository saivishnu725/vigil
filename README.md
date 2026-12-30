# vigil

A multi-region uptime monitor. Probes in several locations check your sites;
a central server only marks a site down when enough locations agree.

- `vigil-server`: the portal, the probe API, voting, alerts and history.
- `vigil-probe`: runs in each location (region) and checks the monitors.

See [PLAN.md](PLAN.md) for the requirements and [DECISIONS.md](DECISIONS.md)
for why things are built the way they are.

## Build

```sh
go build -o bin/ ./cmd/...
go test ./...
```

## Run the server

```sh
bin/vigil-server -addr :8080 -db vigil.db -base-url https://vigil.example.com
```

Open the portal, sign up, then add regions, alert channels and monitors.

| Flag                                                   | Default                 | Meaning                                                                                                                                         |
| ------------------------------------------------------ | ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `-addr`                                                | `:8080`                 | address to listen on                                                                                                                            |
| `-db`                                                  | `vigil.db`              | SQLite database file (all settings and history)                                                                                                 |
| `-base-url`                                            | `http://localhost:8080` | address users open; used in emailed links. `https://` turns on secure cookies                                                                   |
| `-smtp-host`, `-smtp-port`, `-smtp-user`, `-smtp-from` |                         | mail server for email alerts, password resets and invitations. Password from `VIGIL_SMTP_PASSWORD`. Without `-smtp-host` emails are only logged |
| `-heartbeat-url`                                       |                         | fetched every minute so an outside service (e.g. healthchecks.io) can alert you if the server dies                                              |

`GET /healthz` answers `ok` while the server and database work.

### Sending email with Gmail

Any SMTP server works. With a Gmail account:

1. Turn on 2-Step Verification for the account.
2. Create an App Password at <https://myaccount.google.com/apppasswords>.
   Gmail does not accept your normal password here.
3. Start the server with the App Password in `VIGIL_SMTP_PASSWORD`:

```sh
VIGIL_SMTP_PASSWORD='your app password' bin/vigil-server -db vigil.db \
  -smtp-host smtp.gmail.com -smtp-user you@gmail.com -smtp-from you@gmail.com
```

The port defaults to 587, which is what Gmail uses. Keep the password out of
files you commit. Click **Send test** on the **Alerts** page to check it works.

## Run a probe

In the portal, open **Regions**, add a region and copy the command it shows:

```sh
bin/vigil-probe -server https://vigil.example.com -join <code>
```

The probe saves its key to `vigil-probe.key`, so later runs need only
`-server`. Approve the region in the portal and it starts checking.

Each probe needs its own key file. To run several probes from one folder
(for example to try voting on one machine), give each a `-key-file`:

```sh
bin/vigil-probe -server http://127.0.0.1:8080 -join <code> -key-file mumbai.key
bin/vigil-probe -server http://127.0.0.1:8080 -join <code> -key-file frankfurt.key
```

| Flag                              | Default                               | Meaning                                                                  |
| --------------------------------- | ------------------------------------- | ------------------------------------------------------------------------ |
| `-server`                         |                                       | vigil-server address (required)                                          |
| `-join`                           |                                       | one-time join code from the portal (first run only)                      |
| `-key-file`                       | `vigil-probe.key`                     | where the region key is kept                                             |
| `-canaries`                       | `1.1.1.1:443,8.8.8.8:443,9.9.9.9:443` | used to tell whether the probe itself is online                          |
| `-fallback-url`, `-fallback-kind` |                                       | chat or webhook URL alerted when the server is unreachable for 5 minutes |

Ping checks need ICMP. On Linux the probe uses unprivileged ping sockets
when `net.ipv4.ping_group_range` allows its group, and otherwise needs root
or `CAP_NET_RAW`. A probe that can do neither (e.g. on Heroku) logs a
warning once and abstains from ping monitors instead of voting them down;
the **Regions** page lists it under "Can't run".

## Local checks

Add a **Local target** when creating or editing a monitor. It uses the same
format as the regular target. For a web check, enter the full alternate URL,
such as `http://192.168.1.20/health`.

Open the monitor as an owner or editor, choose an approved **Probe**, and
click **Local**. Use a probe that can reach the alternate address. The
probe picks up the request during its next sync (usually within 30 seconds).
Click **Refresh result** to see its response. Upgrade both the server and
the probe to use this feature.

The selected probe uses the monitor's usual timeout and health rules.
An HTTP check reports the response from the alternate address directly,
including any redirect status. A passing check against the origin while
the public address is failing can help narrow the problem to DNS or
another part of the public route. Local results are for diagnosis.

## Accounts and teams

The person who signs up becomes the **owner** of a new organisation.
Everything (monitors, regions, alert channels) belongs to the organisation.

Owners invite teammates from **Team**, choosing what they can do:

| Role   | Can do                                                   |
| ------ | -------------------------------------------------------- |
| owner  | everything, including **Settings** and **Team**          |
| editor | add and change monitors, regions, alerts and maintenance |
| viewer | look only                                                |

Things to know:

- **An account belongs to one organisation.** Accepting an invitation
  creates a new account inside the organisation, so an email that already
  has a vigil account cannot be invited. Invite a different address.
- **Invitations** last 7 days. Until they are used they are listed under
  "Waiting to accept" on the Team page, where an owner can cancel them.
- **Removing a teammate deletes their account.** They are logged out at
  once and can no longer log in. Invite the address again to add them back.
- Owners cannot change their own role or remove themselves.

Without `-smtp-host`, emails (invitations, password resets, alerts) are
written to the server's log, so you can copy the links from there.

## License

This project is licensed under the **GNU General Public License v2.0**.

See the `LICENSE` file for details.

## Author

**Sai Vishnu (svnu)** ([https://svnu.in](https://svnu.in))

Contact me: [root@svnu.in](mailto:root@svnu.in)