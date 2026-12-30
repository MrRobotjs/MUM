---
title: Install MUM
description: Start MUM with Docker Compose, or as one file on Windows, Linux or macOS.
---

Use Docker if your other services already run in containers. Otherwise download one file and start it. Either way there is nothing else to install.

## Docker Compose

Save this as `docker-compose.yml` and set `TZ` to your time zone:

```yaml
services:
  mum:
    image: ghcr.io/mrrobotjs/mum:edge
    restart: unless-stopped
    ports:
      - "5699:5699"
    volumes:
      - mum-data:/data # the database and keys
      - mum-backups:/data/backups # or a folder on another disk
    environment:
      TZ: America/New_York # your time zone
    stop_grace_period: 30s

volumes:
  mum-data:
  mum-backups:
```

To keep [backups](../backup-and-update/) on another disk, replace `mum-backups` in the first list with a folder there, such as `/mnt/backups:/data/backups`. User 1000 must be able to write to it.

Start it with `docker compose up -d`, then open `http://localhost:5699`, or your server's address with the same port.

:::note[Port already in use?]
Change the left number only, for example `"5700:5699"`.
:::

The image is for 64-bit Intel and AMD computers. The word after the colon decides which version you get:

| Tag | What it is |
| --- | --- |
| `edge` | The newest code. Use this one for now. |
| `beta` | The newest prerelease. |
| `latest` | The newest stable release. Until the next stable release it's still an older app that this guide doesn't fit. |

## One file, no Docker

Download the file for your computer from the [releases page](https://github.com/MrRobotjs/MUM/releases):

| Your computer | File |
| --- | --- |
| Windows, 64-bit | `mum-windows-amd64.exe` |
| Linux, 64-bit Intel or AMD | `mum-linux-amd64` |
| Mac with Apple silicon | `mum-macos-arm64` |

MUM isn't signed, so Windows and macOS warn you the first time you start it.

### Windows

1. Put the file in a folder of its own and double-click it.
2. If you see **Windows protected your PC**, choose **More info**, then **Run anyway**.
3. A window opens and shows the address, usually `http://127.0.0.1:5699`. Open it in your browser and keep the window open while you use MUM.

### Linux

```sh
chmod +x mum-linux-amd64
./mum-linux-amd64
```

Open the address it prints.

### macOS

1. Open **Terminal** and run `chmod +x ~/Downloads/mum-macos-arm64`.
2. Double-click the file. macOS stops it the first time.
3. Open **System Settings**, then **Privacy & Security**, scroll down to the message about MUM and choose **Open Anyway**.
4. Start it again and open the address it shows.

To stop MUM, press **Ctrl+C** in its window. That gives it time to finish saving.

## Where your data is

In Docker it's the `mum-data` volume. Without Docker it's one folder:

| System | Folder |
| --- | --- |
| Windows | `%AppData%\MUM` |
| macOS | `~/Library/Application Support/MUM` |
| Linux | `~/.config/MUM` |

To use another folder, start MUM with `--data-dir "path/to/folder"`.

:::caution[Copy the whole folder, not just the database]
It also holds keys that can't be made again. The [backups MUM makes](../backup-and-update/) have everything in them.
:::

## Start MUM with the computer

Docker does this by itself with the example above.

**Windows:** press **Win+R**, type `shell:startup` and press Enter. Put a shortcut to `mum-windows-amd64.exe` in the folder that opens. MUM starts when you sign in.

**Linux with systemd:** create `/etc/systemd/system/mum.service` and adjust the user and paths:

```ini
[Unit]
Description=MUM
After=network-online.target
Wants=network-online.target

[Service]
User=mum
ExecStart=/opt/mum/mum-linux-amd64 --data-dir /var/lib/mum
Restart=on-failure
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

Make sure the user owns `/var/lib/mum`, then run `sudo systemctl enable --now mum`.

Next: [First-time setup](../first-setup/)
