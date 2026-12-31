---
title: Startup options
description: Every setting MUM reads when it starts, in the file, in Docker and on the command line.
---

You can change most of these in MUM itself, under **Settings → System → Network** and **Settings → System → Info**. This page is for setting them where MUM is started, or for getting back in after a mistake.

| Setting | In Docker | At first |
| --- | --- | --- |
| [Address and port](#what-each-one-is-for) | `MUM_LISTEN` | `127.0.0.1:5699` |
| Secure cookies | `MUM_SECURE_COOKIES` | Off |
| Trusted proxies | `MUM_TRUSTED_PROXIES` | None |
| Data folder | `MUM_DATA_DIR` | [Depends on your system](../install/#where-your-data-is) |
| Log level | `MUM_LOG_LEVEL` | `info` |
| Open the browser when MUM starts | Not used in Docker | On for a new installation |

Without Docker you can use the same names as environment variables, or set them in the file or on the command line.

If you set the same thing in more than one place, the command line wins, then the environment variable, then the file. The settings pages change the file. They show a setting from the command line or an environment variable, but can't change it.

## In MUM

**Settings → System → Network** has the address and port, trusted proxies and secure cookies. They have a **Requires restart** badge. After you save one, the page shows what is waiting and how to restart. The message goes away when MUM runs with the new settings.

**Settings → System → Info** has the log level, which changes right away.

## The file

MUM creates `mum-config.json` in its data folder the first time it starts. Restart MUM after you edit it:

```json
{
  "listen": "127.0.0.1:5699",
  "secure_cookies": false,
  "trusted_proxies": [],
  "open_browser": true
}
```

If there's a mistake in it, MUM doesn't start. Its window or log names the file and the problem. The log level is `"log_level"`, such as `"log_level": "debug"`. The data folder can't be set in this file.

## In Docker

Put the settings under `environment` in your `docker-compose.yml`, then run `docker compose up -d`:

```yaml
environment:
  TZ: America/New_York
  MUM_TRUSTED_PROXIES: "172.16.0.0/12"
  MUM_SECURE_COOKIES: "true"
```

Leave `MUM_LISTEN`, `MUM_DATA_DIR` and `MUM_DOCKER` alone in Docker. The image already sets them to fit. To use another port, change the left number under `ports`.

`TZ` is your time zone. MUM uses it for things that follow the clock, such as the hours in which it may search.

## What each one is for

**`listen`:** `127.0.0.1:5699` answers only on this computer. `0.0.0.0:5699` answers on every network the computer is connected to. See [Open MUM to other people](../open-to-others/).

**`secure_cookies`:** turn it on only if everyone opens MUM with `https://`. Signing in over plain `http://` stops working. Visits over `https://` get secure cookies without it, once your proxy is in `trusted_proxies`.

**`trusted_proxies`:** the address of your reverse proxy, or a range such as `172.16.0.0/12`. Separate several with commas on the command line and in environment variables. Never list addresses you don't control: whoever is on the list can tell MUM a false address.

**`open_browser`:** opens MUM in the default browser of the computer it runs on.

**Log level:** `debug`, `info`, `warn` or `error`. Use `debug` while you look for a problem, then go back to `info`.

## On the command line

| Option | Example or meaning |
| --- | --- |
| `--listen` | `--listen 0.0.0.0:5699` |
| `--secure-cookies` | Turns it on. |
| `--trusted-proxies` | `--trusted-proxies 127.0.0.1` |
| `--data-dir` | `--data-dir "path/to/folder"` |
| `--log-level` | `--log-level debug` |
| `--recover-owner` | Sets a new owner password and turns off the owner's authenticator app when you're [locked out](../locked-out/). |
| `--version` | Shows the version without starting MUM. |
