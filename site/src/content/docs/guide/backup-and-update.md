---
title: Back up and update
description: Let MUM back itself up, restore a backup and move to a new version.
---

MUM makes a backup of itself every night and keeps the newest seven. You find them under **Settings → System → Backups**.

A backup has everything in it: people, roles, invites, plans, requests, history, settings and the keys that protect them. MUM keeps working while it makes one, and checks each one afterwards. If a backup fails, the owner gets a [notification](../notifications/) and the page says why.

## Make a backup now

Choose **Back up now**, for example before you change a lot. Backups you make this way stay until you delete them.

MUM also makes a backup by itself before an update changes its database, and before you restore an older backup. It keeps the last three of each.

## Choose when, and how many

Under **Automatic backups** the owner can choose every day or every Monday, the time, and whether to keep 3, 7, 14 or 30. Older ones are deleted only after a new one passed its check. **Settings → System → Jobs** also shows the backup, with its last and next run.

## Keep backups on another disk

At first, backups are in the `backups` folder of MUM's [data folder](../install/#where-your-data-is). If that disk breaks, both are gone, so use another disk if you have one. You can also download a backup now and then and keep it on another computer.

**Without Docker:** enter the full path of a folder under **Backup location** and save. The folder has to exist.

**With Docker:** the page shows the folder, but you change it in your `docker-compose.yml`. Put a folder of your computer in front of `:/data/backups`:

```yaml
    volumes:
      - mum-data:/data
      - /mnt/backups:/data/backups
```

Then run `docker compose up -d`. If your file has no line with `/data/backups` yet, add it. MUM runs as user 1000, which must be able to write to the folder: `sudo chown 1000:1000 /mnt/backups`.

Backups you already have aren't moved. Copy the `.mumbackup` files to the new folder to see them in the list.

## Protect backups with a password

A backup holds your users' details and your servers' keys. Unless you set a password, anyone who gets the file can read them.

Turn on **Protect backups with a password** and choose at least 12 characters. New backups are then encrypted. Older ones stay as they were made.

:::caution[Write the password down]
Keep it somewhere outside MUM. Without it nobody can open the backup, not even you.
:::

## Restore a backup

Only the owner can do this.

1. Open the menu next to a backup and choose **Restore**. For a file you downloaded, choose **Restore from a file**.
2. Enter your MUM password, and the backup password if it has one.
3. Wait until the page says that the backup is ready.
4. Restart MUM. Until then nothing changes, and you can still cancel.

Afterwards:

- Everything in MUM is as it was when the backup was made. What changed since then is lost, but MUM made a backup of that first.
- Your media servers don't change. Someone you removed from Plex stays removed.
- Everyone signs in again, with the password they had then.
- If you use [plans](../make-a-plan/), nobody loses access because the backup is old. Plans that would have ended since then wait under **Subscriptions** until you decide.
- The address and port of MUM on this computer stay the same.

## Move MUM to another computer

1. Download a backup from the old one, then stop MUM there.
2. [Install MUM](../install/) on the new computer and go through the setup. What you enter there is replaced.
3. Choose **Restore from a file**, then restart MUM.

This also helps if MUM no longer starts: begin with a new, empty data folder and restore your last backup.

## Update

**Without Docker:** stop MUM, replace the program file with the new one and start MUM.

**With Docker:**

```sh
docker compose pull
docker compose up -d
```

If the new version has to change the database, MUM makes a backup first. An older version refuses to open the database afterwards. To go back, start the older version with a new, empty data folder and restore the backup called **Before an update**.

## Copy the folder by hand

You can also copy the whole data folder yourself. Stop MUM first, copy the folder and start MUM again. To restore it, stop MUM and put the copy back.

With Docker, run this from the folder that holds your `docker-compose.yml`. The volume is called `<folder>_mum-data`; `docker volume ls` shows the exact name. Replace `myfolder_mum-data` with yours.

```sh
docker compose stop
docker run --rm -v myfolder_mum-data:/data -v "$PWD":/backup alpine tar czf /backup/mum-backup.tgz -C /data .
docker compose start
```

To put it back, which replaces what's in MUM now:

```sh
docker compose stop
docker run --rm -v myfolder_mum-data:/data -v "$PWD":/backup alpine sh -c "find /data -mindepth 1 -maxdepth 1 ! -name backups -exec rm -rf {} + && tar xzf /backup/mum-backup.tgz -C /data && chown -R 1000:1000 /data"
docker compose start
```

In Windows PowerShell write `"${PWD}"` instead of `"$PWD"`.

:::caution[Keep copies private]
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
| `backup.key` | Protects the backup password, if you set one. Without it you enter the password again. |
| `mum-config.json` | How MUM can be reached. |
| `backups` | The backups MUM makes, unless you chose another folder. |
| `Image Cache` | Saved pictures. MUM can load these again, so you may leave them out of a copy. |
