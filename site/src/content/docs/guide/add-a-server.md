---
title: Add a media server
description: Connect Plex, Jellyfin, Emby, Tofa, Audiobookshelf, Kavita, Komga or RomM to MUM.
---

MUM works with Plex, Jellyfin, Emby, Tofa, Audiobookshelf, Kavita, Komga and RomM. You can add several servers of the same kind.

## Add it

1. Open **Settings → Media Servers** and choose the service.
2. Turn the service on if it's off.
3. Choose **Add server** and fill in the fields. [Find the key](#find-the-key) shows where to get the key.
4. Choose **Test Connection**. The button changes to **Connection Successful**.
5. Choose **Add Server**.

MUM then reads the server's people and libraries. **You should see** them under **Users** and on the server's own page. With a large server this can take a while.

| Field | What to enter |
| --- | --- |
| Server Nickname | The name people see in MUM. |
| Server Color | Marks this server in lists and graphs. |
| Server URL | The address MUM uses to reach the server, such as `http://192.168.1.10:8096`. |
| API Key | The key MUM signs in with. RomM uses a username and password instead. |
| Public URL (Optional) | The address other people use. MUM needs it for its Open buttons. |

:::note[MUM runs in Docker and the server is on the same computer?]
Inside a container, `localhost` is the container itself. Use the computer's own address, such as `192.168.1.10`. On Docker Desktop, `host.docker.internal` works too.
:::

MUM is tested with current versions of each server, and the service's page shows which one. If a server is much older, update it first.

## Find the key

Sign in to the server as an administrator first. MUM can only do what the key's owner may do. Menu names can differ a little between versions.

| Server | Where to get it |
| --- | --- |
| Jellyfin | **Dashboard → Advanced → API Keys**. Choose **New API Key** and name it `MUM`. |
| Emby | Open the server's dashboard and choose **API Keys**, or **Security** in older versions. Add a key and name it `MUM`. |
| Audiobookshelf | **Settings → Users → API Keys**. Create a key, choose an administrator as its user and leave the expiration empty. |
| Kavita | Open your user settings and choose **Manage Auth Keys**. Create one that doesn't expire. |
| Komga | Open **My account → API Keys** and generate a key. |
| Tofa | **Admin → Settings → API**. Create a key under **API keys**. See [Tofa keys](#tofa-keys). |
| Plex | See [Plex token](#plex-token). |
| RomM | There's no key. Enter the username and password of an administrator. |

Copy the key right away. Several servers show it only once.

### Plex token

Plex calls the key a token. Use the account that owns the server:

1. Open Plex in your browser and sign in.
2. Open any movie or episode, open its menu and choose **Get Info**, then **View XML**.
3. A new tab opens. At the end of its address, copy what comes after `X-Plex-Token=`.

[Plex's own instructions](https://support.plex.tv/articles/204059436-finding-an-authentication-token-x-plex-token/) have more detail. Plex may end such a token, for example when you change your password and sign out all devices. If MUM loses its connection to Plex, get a new one.

:::caution[Treat keys like passwords]
Whoever has the key can manage your server. Don't show it in pictures or messages.
:::

### Tofa keys

Tofa offers two kinds of key. **Full admin** lets MUM do everything it can with Tofa. **Read only, can stop streams** is enough to watch what's playing, but MUM can't invite people or change them.

### Overseerr

A Plex server has an **Overseerr** tab. Fill it in if you use Overseerr with that server and want its accounts linked to the people in MUM.

## Keep it up to date

MUM reads each server's users and libraries by itself. Under **Settings → Jobs & Cache → Jobs** you choose how often for each server, whether it also happens when MUM starts, and whether to include TV episodes and music tracks.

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
