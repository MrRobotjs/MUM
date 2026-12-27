---
title: Streams
description: See what's playing on your servers, message someone or stop a stream.
---

**Streaming** in the menu opens Streams: everything playing right now on Plex, Jellyfin, Emby and Tofa.

![The Streams page with six people watching across three servers](../../../assets/streams.webp)

## Read a stream

Each card shows the person, the title, how far they are, their device and the quality. It also shows whether the server sends the file as it is (direct play) or converts it first (transcode). Converting takes far more of the server's power.

Change how it looks with the buttons above the streams:

- **Detailed** or **Compact** cards.
- All streams together, by server, or by service.

## Message or stop a stream

Open the menu on a stream's card:

- **Send Message** shows a text on the person's screen, if their app supports it.
- **Terminate Session** stops the stream. You can add a message that says why.

Both need permission. See [Roles and helpers](../roles/).

## See streams on a map

**Streaming Settings** has a **Live User Map**, which shows roughly where streams come from. It needs a free map key from CARTO; the steps are shown there.

## Keep the chosen language on Plex

**Auto Languages** remembers which audio and subtitles someone picked for a show and picks the same for its other episodes. It changes only that person's choice.

Turn it on per Plex server under **Settings → Media Servers → Plex**. You decide whether it follows a whole show or only a season, and whether it looks at new episodes too.

## If a stream is missing

- Audiobookshelf, Kavita, Komga and RomM don't report streams to MUM.
- **Settings → System → Info → Live updates** shows whether each server is connected and when its last update came. If a connection drops, MUM keeps trying to reconnect, and streams can be out of date until it's back. Choose a server to see what went wrong.
