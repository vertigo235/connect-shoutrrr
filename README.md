# connect-shoutrrr

A Connect Local service module that reports printer events to [shoutrrr](https://github.com/nicholas-fedor/shoutrrr)
targets: Telegram, Gotify, Discord, Slack, SMTP/email, MQTT, Bark, Matrix,
Mattermost, Ntfy, PagerDuty, Pushbullet, Pushover, Signal and more.

Self-contained: no Apprise server, no external daemon, no account. Each
notification URL the operator writes carries its own credentials; the module
sends in-process, validates its egress, and keeps a small cursor file so no
event is reported twice across restarts.

## Install

Build the module and place it in a release directory:

```sh
./build.sh
```

`./build.sh` creates `release/` next to `module.yaml`: the manifest at the
root, `README.md`, one binary named `prusa-connect-shoutrrr_linux_amd64`, and a
`checksums.txt` covering the three files.

Install it through the server:

```sh
prusa-connect module add github.com/vertigo235/connect-shoutrrr@0.3.0 -from ./release -approve
```

(Use `-from` with the release directory; without `-approve` the module is
installed switched off.)

## Settings

| Setting | Meaning |
|---|---|
| `urls` | One Shoutrrr service URL per line, including credentials. This is a secret setting. Required unless `dry_run` is on. |
| `*_host` | Visible hostname or IP declarations for self-hosted/custom services. The value must match the host in the corresponding URL; ports stay in the URL and are limited to the ports shown in the install egress review. |
| `events` | Which events to report. Choose from `job_started`, `job_settled`, `printer_online`, `printer_offline`, `printer_issues`, `new_printer` and `upload_failed`. Default: `job_started`, `job_settled`. |
| `job_outcomes` | Which print results to report for `job_settled`: `finished`, `failed`, `cancelled`, `unknown`. Default: all four. |
| `device_names` | Fallback names from device id to name, used only when the server cannot tell a name. Default `{}`. |
| `dry_run` | Only log what would be sent and send nothing. On by default. |
| `debug` | Write a detailed log file to the module's data directory. Off by default. No credentials are written. |
| `test_message` | One test message. Type any text, save, and the module sends it once through the same send path as events (dry_run logs what would be sent). Clear the field afterwards or future configures resend it. Empty by default. |

### Blank options

- `events` blank: every event type the module observes is reported (the bus follows everything the module may observe). Use dry_run to stay quiet.
- `job_outcomes` blank: all four print results are reported.
- `device_names` blank: every event falls back to whatever the server's `device.get` answers, or the literal "Printer".
- `urls` blank with dry_run off is refused at configure time (`urls are required unless dry_run is on`).

## Events

| Event | Message |
|---|---|
| `job_started` | printer, file and start time |
| `job_settled` | printer, file, result, duration, filament used and end time |
| `printer_online`, `printer_offline` | optional, off by default |
| `printer_issues` | printer, the reason list (worst severity wins), off by default |
| `new_printer` | model, serial and firmware of a printer waiting for approval |
| `upload_failed` | printer, transfer state, reason, and how much was sent |

Level mapping: finished/started → info, failed → error, cancelled/interrupted
→ warning. Issue severity maps onto shoutrrr levels by reason: error → error,
warning → warning, info → info.

## Security

The module reads the events as itself (`observe` permission). It sends only to
fixed service hosts or visible host options declared under `egress`; configure-time
validation rejects unknown schemes, host mismatches, undeclared endpoint overrides
and unsupported ports. Credentials stay in the secret `urls` setting, and redirects
are disabled. Message contents include printer name, file name, result, progress,
duration, filament used, timestamps, offline reasons, issue/dialog text, upload
state/reason/byte counts, new-printer model/serial/firmware, and the test text.

## Build

```sh
./build.sh
```

or directly:

```sh
go build -trimpath -o prusa-connect-shoutrrr_linux_amd64 .
```

Requires Go ≥ 1.27 (the toolchain downloads automatically). Shoutrrr reports
through plain HTTPS to the endpoints the URLs name; keep the URLs on a trusted
network or use `https`/private endpoints.

## License

MIT, see LICENSE.
