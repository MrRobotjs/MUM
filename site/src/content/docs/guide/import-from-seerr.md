---
title: Import from Seerr
description: Bring over the requests, issues and blocked titles from Seerr, Overseerr or seerr-ng.
---

If people already request in Seerr, MUM can bring over what they asked for, with the original dates and who asked. It works with Seerr, Overseerr and seerr-ng. From seerr-ng, MUM imports movies and shows only.

## Before you start

- [Add your media servers](../add-a-server/) and sync them. MUM recognises people by the Plex, Jellyfin or Emby account they use in Seerr, so [those accounts must be linked](../link-accounts/) to MUM accounts. Names are never compared.
- [Connect your Arr apps](../connect-arr-apps/). Then MUM can follow requests that are still on their way.

## Import

1. Open **Settings → Discover** and choose **Import** under **Import from Seerr**.
2. Enter Seerr's address and its API key, which you find in Seerr under **Settings → General**. MUM uses the key once and doesn't save it.
3. Choose **Check**. A bar shows how far MUM is. Nothing is imported yet.
4. Look at what MUM found: how much there is to add, and who has no linked account in MUM.
5. Untick what you don't want and choose **Import**. You can close the window; the import goes on.

You can import again later. Only what's new is added, and requests you deleted in MUM stay deleted.

## What comes over

- **Requests**, with their seasons, 4K and status. A request that waits for a decision in Seerr waits for you on the **Requests** page.
- **Issues**, open or fixed, with their comments. Only the person who reported one and the people who handle issues see it.
- **Blocked titles** that someone blocked by hand. Overseerr has none.

Passwords, permissions, request limits, watchlists and Seerr's settings don't come over.

## Good to know

- Nothing is sent to your Arr apps and nobody gets a notification. MUM only reads from Seerr.
- What MUM already has stays as it is. If someone made the same request in both, MUM keeps its own.
- An approved request that isn't in a library yet is followed in the Arr app that has it. If none of your Arr apps has it, it's listed as failed, and **Retry** sends it.
- People without a linked account are skipped. Link them and import again to add their requests.
- Titles that TMDB no longer lists are left out.
