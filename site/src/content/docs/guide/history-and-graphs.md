---
title: History and graphs
description: Look back at who played what, and see when your servers are busy.
---

MUM saves what people play from the day you add a server. To see older plays, [bring in old history](../old-history/).

## History

**History** lists plays from Plex, Jellyfin, Emby and Audiobookshelf. Filter it by server, person, or where the record came from:

- **Recorded by MUM** was seen while it played.
- **Imported** was read afterwards, from the server's own history or from Tautulli. Plays from a server's own history have fewer details.

A person's own page has a **History** tab with only their plays.

Helpers see IP addresses here only with the **See IP Addresses** permission, and **Delete mode** only with **Delete History**. See [Roles and helpers](../roles/).

:::caution
**Delete mode** removes records for good. The media server's own history stays as it is.
:::

## Graphs

**Graphs** turns the history into pictures: plays per day and hour, how many streams ran at once, and the most active people and platforms. They cover Plex, Jellyfin and Emby, for up to a year at a time. They use plays MUM recorded and plays [imported from Tautulli](../old-history/#import-from-tautulli), not a server's own history.

![Graphs of plays over time](../../../assets/graphs.webp)

- **Media Type** shows movies, shows and music separately.
- **Stream Type** shows direct plays and transcodes. Many transcodes can mean people chose a lower quality than they need.
- **Play Totals** adds everything up over a longer time.

Show all servers together or each one separately.

## Your servers' health

The **Dashboard** shows each server and Arr app with its last 24 hours, so you can see when something was offline. Open a server for its own page. Plex and Tofa also report how busy the computer is.
