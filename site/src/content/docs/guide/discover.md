---
title: Set up Discover
description: Let people browse movies, shows and music and ask for what's missing.
---

Discover is where people browse titles, see what you already have and request the rest.

![Discover with posters for movies and shows](../../../assets/discover.webp)

## Turn it on

1. [Connect Radarr, Sonarr or Lidarr](../connect-arr-apps/). Radarr gets movies, Sonarr gets shows and Lidarr gets albums.
2. Open **Settings → Discover** and turn on **Discover**. People can now browse.
3. Turn on requests.
4. Decide who may request what. See below.

**You should see** **Discover** in the menu, with rows of titles. Titles you already have show that they're available.

You can use Discover without requests, just to show people what's there.

## Who may request

Requesting is a permission, with separate ones for movies, series, 4K and music. To let everybody request movies and series, turn those on for **@everyone** under **Settings → Users & Access → Roles**.

For each kind there is also an automatic approval permission. Requests from people who have it go straight to the Arr app. Everyone else's wait until [someone approves them](../approve-requests/).

:::tip[Start small]
4K files are large and one request for an artist's albums adds up quickly. Give those permissions to a few people first.
:::

## What people do

1. Open **Discover** and search or browse.
2. Open a title and choose to request it. For shows they pick seasons, for music single albums.
3. Follow it under **Requests**, or get a [notification](../notifications/) when it's ready.

It works the same way on a phone. People can also [request titles in Discord](../discord-bot/#take-requests-in-discord), if you set up the bot.

## Search by number

Some titles share a name. To find exactly one, search for its number, or paste the address of its page:

| Kind | What you can search for |
| --- | --- |
| Movies | `tt0133093` (IMDb), `tmdb:603`, or the address of its page at IMDb or TMDB |
| Shows | `tt0944947` (IMDb), `tmdb:1399`, `tvdb:121361`, or the address of its page at IMDb or TMDB |
| Music | The MusicBrainz ID of the album, or the address of its page at MusicBrainz or ListenBrainz |

A number alone, such as 1917, is searched as a name. For TMDB and TVDB, type the name of the site and a colon before it.

## Where the information comes from

Movies and shows come from TMDB. The Docker image and the downloadable files have a key built in. If you built MUM yourself, there may be no key, and Discover searches through Radarr and Sonarr instead. You can add your own free key under **Settings → Integrations**. Music comes from MusicBrainz and ListenBrainz, and album covers from the Cover Art Archive.
