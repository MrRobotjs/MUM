---
title: Startup options
description: Every setting MUM reads when it starts, in the file, in Docker and on the command line.
---

Almost everything in MUM is set in the app itself. These few settings are read when MUM starts, so restart it after a change.

| Setting | In Docker | At first |
| --- | --- | --- |
| [Address and port](#what-each-one-is-for) | `MUM_LISTEN` | `127.0.0.1:5699` |
| Secure cookies | `MUM_SECURE_COOKIES` | Off |
| Trusted proxies | `MUM_TRUSTED_PROXIES` | None |
| Data folder | `MUM_DATA_DIR` | [Depends on your system](../install/#where-your-data-is) |
| Log level | `MUM_LOG_LEVEL` | `info` |

Without Docker you can use the same names as environment variables, or set them in the file or on the command line.

If you set the same thing in more than one place, the command line wins, then the environment variable, then the file.

## The file

MUM creates `mum-config.json` in its data folder the first time it starts:

```json
{
  "listen": "127.0.0.1:5699",
  "secure_cookies": false,
  "trusted_proxies": []
}
```

If there's a mistake in it, MUM doesn't start. Its window or log names the file and the problem. The data folder and the log level can't be set in this file.

## In Docker

Put the settings under `environment` in your `docker-compose.yml`, then run `docker compose up -d`:

```yaml
environment:
  TZ: America/New_York
  MUM_TRUSTED_PROXIES: "172.16.0.0/12"
  MUM_SECURE_COOKIES: "true"
```

Leave `MUM_LISTEN` and `MUM_DATA_DIR` alone in Docker. The image already sets them to fit. To use another port, change the left number under `ports`.

`TZ` is your time zone. MUM uses it for things that follow the clock, such as the hours in which it may search.

## What each one is for

**`listen`:** `127.0.0.1:5699` answers only on this computer. `0.0.0.0:5699` answers on every network the computer is connected to. See [Open MUM to other people](../open-to-others/).

**`secure_cookies`:** turn it on only if everyone opens MUM with `https://`. Signing in over plain `http://` stops working.

**`trusted_proxies`:** the address of your reverse proxy, or a range such as `172.16.0.0/12`. Separate several with commas on the command line and in environment variables. Never list addresses you don't control: whoever is on the list can tell MUM a false address.

**Log level:** `debug`, `info`, `warn` or `error`. Use `debug` while you look for a problem, then go back to `info`.

## On the command line

| Option | Example or meaning |
| --- | --- |
| `--listen` | `--listen 0.0.0.0:5699` |
| `--secure-cookies` | Turns it on. |
| `--trusted-proxies` | `--trusted-proxies 127.0.0.1` |
| `--data-dir` | `--data-dir "path/to/folder"` |
| `--log-level` | `--log-level debug` |
| `--recover-owner` | Gives you a way back in when you're [locked out](../locked-out/). |
| `--version` | Shows the version without starting MUM. |
