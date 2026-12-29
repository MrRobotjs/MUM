---
title: Back up and update
description: Copy MUM's data safely, restore it and move to a new version.
---

Back up before every update. MUM changes its database to fit the new version when it starts, and an older version refuses to open it afterwards.

## Without Docker

**Back up**

1. Stop MUM.
2. Copy the whole [data folder](../install/#where-your-data-is) somewhere safe.
3. Start MUM.

**Update**

1. Stop MUM and back up.
2. Replace the program file with the new one.
3. Start MUM.

**Restore:** stop MUM, put the copied folder back and start MUM.

## With Docker

Run these from the folder that holds your `docker-compose.yml`. The volume is called `<folder>_mum-data`; `docker volume ls` shows the exact name. Replace `myfolder_mum-data` with yours.

**Back up**

```sh
docker compose stop
docker run --rm -v myfolder_mum-data:/data -v "$PWD":/backup alpine tar czf /backup/mum-backup.tgz -C /data .
docker compose start
```

**Update**

```sh
docker compose pull
docker compose up -d
```

**Restore.** This replaces what's in MUM now:

```sh
docker compose stop
docker run --rm -v myfolder_mum-data:/data -v "$PWD":/backup alpine sh -c "rm -rf /data/* /data/.mum.lock && tar xzf /backup/mum-backup.tgz -C /data && chown -R 1000:1000 /data"
docker compose start
```

In Windows PowerShell write `"${PWD}"` instead of `"$PWD"`.

:::caution[Keep backups private]
They contain your servers' keys and your users' details. See [Privacy and security](../privacy-and-security/).
:::

## What's in the folder

| File | What it is |
| --- | --- |
| `mum.sqlite`, with `-wal` and `-shm` | The database. |
| `invitation.key`, `plex.key` | Keys that protect invite links and Plex sign-ins. They can't be made again. |
| `authenticator.key` | Protects people's [authenticator apps](../authenticator-app/), if anyone uses one. Without it their codes can't be checked, so they can't sign in. |
| `stripe.key` | Protects your Stripe key, if you take payments. Without it you enter the Stripe key again. |
| `discord.key` | Protects the token of your [Discord bot](../discord-bot/), if you use it. Without it you paste the token again. |
| `mum-config.json` | How MUM can be reached. |
| `Image Cache` | Saved pictures. MUM can load these again, so you may leave them out of a backup. |
