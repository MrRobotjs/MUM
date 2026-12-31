---
title: Change what someone can open
description: Change libraries and features, set an end date, or turn someone's access off.
---

You can change one person or many at once. MUM makes the change on the media servers for you.

A helper needs the [permission](../roles/) for it: **Edit Users** for most changes, **Link Accounts** for linked accounts and **Delete Users** for deleting. They only see the sections they may use.

## Review an unconfirmed change

If MUM lost the server's answer, it pauses sync to protect the affected accounts. Sign in as the admin who made the change, select a person in **Settings → Users & Access → People** and open **Edit Users**. The previous changes appear before you can make another edit. Check the names in the review, which may include people outside your current selection.

Choose **Check again** to ask the server what happened without sending the change again. **Refresh status** reloads the results MUM has recorded.

If you have checked the server yourself and want to resume sync, choose **Ignore**, review the count and choose **Confirm ignore**. This ends review for all unconfirmed results shown and keeps an audit record. MUM won't repeat or undo the changes. Choose **Continue** to return to editing. The next sync can update accounts to match what happened on the server.

## Find someone

**Settings → Users & Access → People** lists everyone with a MUM account once, with the servers they use. The search also finds the usernames and email addresses they have on your servers.

**Filters** narrows the list:

- **Account type:** people with a MUM username, or people who only sign in through a media server.
- **Signed in to MUM:** people who have signed in, or never have.
- **Server**, **Role**, **Badge** and **Discord**.

The two buttons beside **Filters**, or beside the search box on a phone, switch between a grid of cards and a table. MUM remembers your choice in this browser. In the table, the arrow beside a name opens the person's account on each server, and the menu with more options chooses the columns. On a narrow screen some columns hide, and you can swipe the table sideways to see the rest.

To see the accounts of one server only, open that server and choose **Users**.

## Change it

1. Open **Settings → Users & Access → People** and select one or more people.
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

**Delete** removes the selected server account. For Plex, removing a friendship can affect shares on other servers. The person's Plex login stays intact.

If someone declines a Plex invitation, their server account can still show **Pending** after sync. To remove the stale entry, select just that server account and start a new **Delete** action. When Plex confirms there’s no friendship, server share or outstanding server or Home invitation, MUM can remove the local record and its play history. A separate friend request can stay open. Review the confirmation before deleting.

## End access on a date

There are two dates on a person's page:

- **Service expiry** ends their access on the media servers.
- **Local expiry** ends their sign-in to MUM. Their media accounts stay as they are.

## Add someone who isn't on a server

**Add Person** on **People** makes a MUM account without any server, for example for a helper. Give it a password and [a role](../roles/).
