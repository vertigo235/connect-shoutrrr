# prusa-connect-shoutrrr

A Connect Local service module that reports printer events to [shoutrrr](https://github.com/nicholas-fedor/shoutrrr)
targets: Telegram, Gotify, Discord, Slack, SMTP/email, MQTT, Bark, Matrix,
Mattermost, Ntfy, PagerDuty, Pushbullet, Pushover, Signal and more.

Self-contained: no Apprise server, no external daemon, no account. Each
notification URL the operator writes carries its own credentials; the module
sends in-process and keeps a small cursor file so no event is reported twice
across restarts.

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
prusa-connect module add github.com/plexu/prusa-connect-shoutrrr@0.1.2 -from ./release -approve
```

(Use `-from` with the release directory; without `-approve` the module is
installed switched off.)

## Settings

| Setting | Meaning |
|---|---|
| `urls` | One shoutrrr service URL per line, e.g. `telegram://bot_token@chat_id`, `gotify://app_token@host`, `discord://token@webhook_id`. Credentials live in the URLs and are never sent anywhere but the endpoints they name. Required unless `dry_run` is on. **Not a secret option**: shoutrrr URLs embed credentials and the core only allows egress options of `string`/`url` type, so this value is visible in the module's settings page — treat the setting as credential-bearing. |
| `events` | Which events to report. Choose from `job_started`, `job_settled`, `printer_online`, `printer_offline`, `printer_issues`, `new_printer` and `upload_failed`. Default: `job_started`, `job_settled`. |
| `job_outcomes` | Which print results to report for `job_settled`: `finished`, `failed`, `cancelled`, `unknown`. Default: all four. |
| `device_names` | Fallback names from device id to name, used only when the server cannot tell a name. Default `{}`. |
| `dry_run` | Only log what would be sent and send nothing. On by default. |
| `debug` | Write a detailed log file to the module's data directory. Off by default. No credentials are written. |
| `test_message` | One test message. Type any text, save, and the module sends it once through the same send path as events (dry_run logs what would be sent). Clear the field afterwards or future configures resend it. Empty by default. |

### Blank options

- `events` blank (`[]`): the module stays fully configured but subscribes to nothing and sends nothing — a quiet off, by design. An accidental empty `types` payload is not possible because the loop guards on an empty list.
- `job_outcomes` blank: every settled print is filtered out (no outcome matches), while `job_started` still reports.
- `device_names` blank: every event falls back to whatever the server's `device.get` answers, or the literal "Printer".
- `urls` blank with dry_run off is refused at configure time (`urls are required unless dry_run is on`).

## Events

| Event | Message |
|---|---|
| `job_started` | printer, file and start time |
| `job_settled` | printer, file, result, duration, filament used and end time |
| `printer_online`, `printer_offline` | optional, off by default |
| `printer_issues` | printer, the reason list (worst severity wins), off by default |
| `new_printer` | code, model, serial and firmware of a printer waiting for approval |
| `upload_failed` | printer, transfer state, reason, and how much was sent |

Level mapping: finished/started → info, failed → error, cancelled/interrupted
→ warning. Issue severity maps onto shoutrrr levels by reason: error → error,
warning → warning, info → info.

## Security

The module reads the events as itself (`observe` permission). It sends only to
the endpoints named in `urls`; the manifest declares that under `egress` so the
install dialog shows it. The URLs embed credentials; the core only allows
egress options of `string`/`url` type, so no secret egress exists and this
value is visible on the module's settings page. Message contents: printer name, file name, result,
duration, filament used and end time.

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
