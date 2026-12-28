---
title: Change what someone can open
description: Change libraries and features, set an end date, or turn someone's access off.
---

You can change one person or many at once. MUM makes the change on the media servers for you.

A helper needs the [permission](../roles/) for it: **Edit Users** for most changes, **Link Accounts** for linked accounts and **Delete Users** for deleting. They only see the sections they may use.

## Change it

1. Open **Users** and select one or more people.
2. Choose **Edit Users**.
3. Pick what to change, then save.

| Section | What it does |
| --- | --- |
| Library access | The libraries they can open on each server. |
| Expiration | The day their access ends, or none. |
| Features | Allow Downloads, Live TV, Plex Home and 4K transcoding, where the server has them. |
| Purge protection | Keeps them out of [inactivity purges](../inactive-people/). |
| Linked accounts | Which MUM account each server account belongs to. |
| Server access | Disable, re-enable or delete their server account. |

To check a change, open the person's page: it lists the libraries they can open now. You can also look at the account on the media server itself.

### 4K transcoding

With **Allow 4K Transcode** off, MUM stops a stream when the server has to convert a 4K video for that person. Playing a 4K video as it is stays possible.

## Turn access off for a while

**Disable** keeps the person in MUM, with their history and settings, so **Re-enable** can put things back. What happens on the server differs:

| Server | Disable |
| --- | --- |
| Plex | Stops sharing with them. Coming back may need a new invitation. |
| Jellyfin, Emby | Takes away their libraries, Live TV and channels. |
| Audiobookshelf, Kavita, Komga | Takes away every library. |
| RomM | Hides every platform. |
| Tofa | Removes their access. Coming back needs a new invitation by email, at most one a day. |

**Delete** removes the account from the media server for good.

## End access on a date

There are two dates on a person's page:

- **Service expiry** ends their access on the media servers.
- **Local expiry** ends their sign-in to MUM. Their media accounts stay as they are.

## Add someone who isn't on a server

**Users → Add User** makes a MUM account without any server, for example for a helper. Give it a password and [a role](../roles/).
