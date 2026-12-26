---
title: Locked out
description: Get back in when you can't sign in to the owner account.
---

If you forgot the owner's password, you can set a new one from the computer MUM runs on.

## Without Docker

1. Stop MUM.
2. Open a terminal in the folder with the program file and run the line for your system.

Windows:

```sh
.\mum-windows-amd64.exe --recover-owner --data-dir "$env:APPDATA\MUM"
```

macOS:

```sh
./mum-macos-arm64 --recover-owner --data-dir ~/Library/Application\ Support/MUM
```

Linux:

```sh
./mum-linux-amd64 --recover-owner --data-dir ~/.config/MUM
```

3. Follow the questions, then start MUM again.

Use your own folder if you keep the data somewhere else.

## With Docker

Run these from the folder with your `docker-compose.yml`:

```sh
docker compose stop
docker compose run --rm mum --recover-owner --data-dir /data
docker compose start
```

## Someone else is locked out

- **They use their media server login:** they reset the password on that server.
- **They have a MUM password:** the owner can set a new one on their page.
- **Their access ended:** check **Service expiry** and **Local expiry** on their page, and their [plan](../missed-payments/) if they have one.

## You're an administrator, not the owner

Ask the owner to set a new password for you. Administrators can't reset the owner's.
