<div align="center">

<img src="frontend/public/icons/mum-192.png" alt="" width="96" />

# MUM

**One guest list for every media server you run.**

[![Docker build](https://github.com/MrRobotjs/MUM/actions/workflows/docker-publish.yml/badge.svg)](https://github.com/MrRobotjs/MUM/actions/workflows/docker-publish.yml)
[![License: AGPL-3.0](https://img.shields.io/github/license/MrRobotjs/MUM?style=flat)](LICENSE)
[![GitHub stars](https://img.shields.io/github/stars/MrRobotjs/MUM?style=flat)](https://github.com/MrRobotjs/MUM/stargazers)

[Quick start](#quick-start) &ensp;&bull;&ensp; [Website](https://mrrobotjs.github.io/MUM/) &ensp;&bull;&ensp; [Guide](https://mrrobotjs.github.io/MUM/guide/install/) &ensp;&bull;&ensp; [Discord](https://discord.gg/QGHQWpGNgX) &ensp;&bull;&ensp; [Report a problem](https://github.com/MrRobotjs/MUM/issues/new) &ensp;&bull;&ensp; [Donate](https://www.paypal.com/donate/?business=D7BJAJ9ZY4GRC&no_recurring=0&currency_code=USD)

<img src="docs/screenshots/streams.webp" alt="The Streams page with people watching across several media servers" width="840" />

</div>

MUM (Multimedia User Management) looks after the people on your media servers: who gets in, what they can open, what they ask for and what they're watching. You host it yourself.

## What it does

- **Invites:** send one link that sets someone up on several servers, with the libraries you picked. Limit how often it works and how long their access lasts.
- **People:** see each person's accounts on every server in one place, and change what they can open.
- **Streams, history and graphs:** see what's playing, stop a stream and look back at who watched what.
- **Requests:** people browse movies, shows and music and ask for what's missing. Approved requests go to Radarr, Sonarr or Lidarr. What people already requested in Seerr or Overseerr can be brought over.
- **Subscriptions:** offer free, trial or paid plans. People pay on Stripe's own page, so card details never reach MUM.
- **Arr apps:** keep searching for missing titles at a gentle pace, and clear downloads that got stuck.
- **Discord:** a built-in bot shows your servers and streams, takes requests and lets people report problems. Webhooks post the events you choose to a channel.
- **Notifications:** hear about requests, problems and servers on your phone or computer. MUM is a web app, so on an iPhone you add it to your Home Screen first.
- **Helpers:** give other people roles with only the permissions they need.

| Discover | Dashboard |
| :---: | :---: |
| <img src="docs/screenshots/discover.webp" alt="Discover with posters for movies and shows" /> | <img src="docs/screenshots/dashboard.webp" alt="The dashboard with the health of each server and Arr app" /> |

<div align="center"><img src="docs/screenshots/subscriptions.webp" alt="Subscriptions with members, trials and monthly income" width="640" /></div>

The people, servers and titles in these pictures are invented.

## Works with

| Media | Servers |
| --- | --- |
| Movies, shows and music | Plex, Jellyfin, Emby, Tofa |
| Audiobooks and podcasts | Audiobookshelf |
| Comics, manga and books | Kavita, Komga |
| Games | RomM |

It also connects to Radarr, Sonarr, Lidarr, Discord and Stripe. Servers differ in what they allow, so MUM offers only what each one supports.

## Quick start

### Docker Compose

Save this as `docker-compose.yml`:

```yaml
services:
  mum:
    image: ghcr.io/mrrobotjs/mum:edge
    restart: unless-stopped
    ports:
      - "5699:5699" # change the left number to use another port
    volumes:
      - mum-data:/data # the database and keys
      - mum-backups:/data/backups # or a folder on another disk, such as /mnt/backups:/data/backups
    environment:
      TZ: America/New_York # your time zone
      # Behind a reverse proxy, trust it for visitors' real addresses and HTTPS:
      # MUM_TRUSTED_PROXIES: "172.16.0.0/12"
    stop_grace_period: 30s

volumes:
  mum-data:
  mum-backups:
```

```sh
docker compose up -d
```

Open `http://localhost:5699`, or your server's address, and create the owner account.

`edge` is built from the newest code for 64-bit Intel and AMD computers. Use it for now: `latest` is still an older app that these instructions don't fit, until the next stable release.

<details>
<summary>All image tags</summary>

| Tag | What it is |
| --- | --- |
| `edge` | The newest code on `main` |
| `beta` | The newest prerelease |
| `latest` | The newest stable release |
| `v2026.03.01` | One release, by its version |
| `edge-<commit>` | One build of `main`, by its full commit |

</details>

<details>
<summary>Build the image yourself</summary>

```sh
git clone https://github.com/MrRobotjs/MUM.git
cd MUM
docker compose up -d --build
```

</details>

To update, run `docker compose pull` and `docker compose up -d`. MUM makes a backup by itself before a new version changes its database.

### Windows, Linux and macOS

MUM is also a single file with everything built in. There is nothing else to install: start the file and open the address it shows.

| Your computer | File |
| --- | --- |
| Windows, 64-bit | `mum-windows-amd64.exe` |
| Linux, 64-bit Intel or AMD | `mum-linux-amd64` |
| Mac with Apple silicon | `mum-macos-arm64` |

Download them from the [releases page](https://github.com/MrRobotjs/MUM/releases). MUM isn't signed, so Windows and macOS warn you the first time; the [guide](https://mrrobotjs.github.io/MUM/guide/install/#one-file-no-docker) shows how to allow it.

## Guide

The [guide](https://mrrobotjs.github.io/MUM/guide/install/) explains setup, every feature and common situations, step by step. [Getting started](deploy/GETTING_STARTED.md) has the essentials without the website. For scripts and other apps, MUM has API documentation built in.

## Security

Passwords are stored with Argon2id. Without Docker, MUM answers only on its own computer until you change that. Please report security problems privately, as described in [SECURITY.md](SECURITY.md).

## How MUM is made

This project was written entirely by AI agents. A human monitors and reviews their work, and security is kept in mind throughout.

## Development

You need Go and Node.js to build MUM, but not to run it.

```sh
cd frontend && npm ci && npm run build
cd .. && go build -o mum ./server
go test ./...
```

`npm run dev` in `frontend/` starts a development server that passes API calls to a MUM running on port 5699. `go run ./tools/release -version vX.Y.Z` builds the files for every system. For a release, run the **Release files** workflow with the version: it builds and starts the files, then leaves a draft to check and publish. To add support for another app, see [media servers](server/providers/README.md) or [Arr apps](server/arrapps/README.md).

## Contributing

Issues and pull requests are welcome. By contributing, you agree that your contributions are licensed under AGPL-3.0, like the rest of the project.

## License

Copyright (C) 2025-2026 Christopher (MrRobotjs) and MUM contributors.

MUM is free software: you can redistribute it and/or modify it under the terms of the GNU Affero General Public License, version 3, as published by the Free Software Foundation. See [LICENSE](LICENSE) for the full text.

In short: anyone may use, study, change and share MUM, including commercially. If you distribute a modified version, or let people use a modified version over a network, you must make its complete source code available to them under the same licence.

MUM is distributed WITHOUT ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. Third-party components keep their own licences; release builds include them in `licenses/` and `THIRD_PARTY_LICENSES.md`.
