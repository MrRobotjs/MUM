---
title: Add a media server
description: Connect Plex, Jellyfin, Emby, Tofa, Audiobookshelf, Kavita, Komga or RomM to MUM.
---

MUM works with Plex, Jellyfin, Emby, Tofa, Audiobookshelf, Kavita, Komga and RomM. You can add several servers of the same kind.

## Add it

1. Open **Settings → Media Servers** and choose the service.
2. Turn the service on if it's off.
3. Choose **Add server**, fill in the fields and test the connection.
4. Save.

| Field | What to enter |
| --- | --- |
| Server Nickname | The name people see in MUM. |
| Server Color | Marks this server in lists and graphs. |
| Server URL | The address MUM uses to reach the server, such as `http://192.168.1.10:8096`. |
| API Key | A key made by an administrator of that server. RomM uses a username and password instead. |
| Public URL (Optional) | The address other people use. MUM needs it for its Open buttons. |

:::note[MUM runs in Docker and the server is on the same computer?]
Inside a container, `localhost` is the container itself. Use the computer's own address, such as `192.168.1.10`. On Docker Desktop, `host.docker.internal` works too.
:::

MUM is tested with current versions of each server, and the service's page shows which one. If a server is much older, update it first.

### Tofa keys

Tofa offers two kinds of key. **Full admin** lets MUM do everything it can with Tofa. **Read only, can stop streams** is enough to watch what's playing, but MUM can't invite people or change them.

### Overseerr

A Plex server has an **Overseerr** tab. Fill it in if you use Overseerr with that server and want its accounts linked to the people in MUM.

## Keep it up to date

MUM reads each server's users and libraries by itself. Under **Settings → Jobs** you choose how often for each server, whether it also happens when MUM starts, and whether to include TV episodes and music tracks.

To read a server right now, open it and choose **Sync users** or **Sync libraries**.

## What each server allows

Servers differ in what they let other apps do, so some options are missing for some servers.

| Server | Invites and accounts | Library access per person | Browse titles | See and stop streams | Bring in old history |
| --- | --- | --- | --- | --- | --- |
| Plex | Yes | Yes | Yes | Yes | Yes |
| Jellyfin | Yes | Yes | Yes | Yes | Yes |
| Emby | Yes | Yes | Yes | Yes | Yes |
| Tofa | Yes | No | Yes | Yes | No |
| Audiobookshelf | Yes | Yes | Yes | No | Yes |
| Kavita | Yes | Yes | Yes | No | No |
| Komga | Yes | Yes | Yes | No | No |
| RomM | Yes | No | Yes | No | No |
