---
title: Locked out
description: Get back in when you can't sign in to the owner account.
---

If you forgot the owner's password, you can set a new one from the computer MUM runs on. The same steps turn off the owner's [authenticator app](../authenticator-app/), if you lost your phone and your recovery codes.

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

If your MUM requires an [authenticator app](../authenticator-app/#choose-who-has-to-use-one), you set up a new one when you sign in. If `authenticator.key` is missing from the data folder, that can't work, so recovering the owner also sets **Authenticator app** back to **Nobody**.

## Someone else is locked out

- **They use their media server login:** they reset the password on that server.
- **They have a MUM password:** the owner can set a new one on their page.
- **They lost the phone with their [authenticator app](../authenticator-app/):** one of their recovery codes signs them in. Without those, the owner can turn it off for them on their page, under **Security**.
- **Their access ended:** check **Service expiry** and **Local expiry** on their page, and their [plan](../missed-payments/) if they have one.

## You're an administrator, not the owner

Ask the owner to set a new password for you. Administrators can't reset the owner's.
