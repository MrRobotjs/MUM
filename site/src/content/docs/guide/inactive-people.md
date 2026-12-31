---
title: Remove inactive people
description: Find people who haven't played anything for a while and remove them from Plex.
---

A purge finds people on your Plex servers who haven't played anything for some time and removes the ones you choose.

:::danger[This can't be undone]
It removes people from Plex and deletes their server accounts and play history from MUM. [Make a backup](../backup-and-update/) first if you're unsure. It brings back what MUM knew, but not the accounts on your servers.
:::

## Before you start

MUM can only judge what it knows. If it was installed recently, [bring in old history](../old-history/) first. Otherwise people who watched a lot last month can look inactive.

Turn on **Purge protection** for people who should always stay, such as family.

## Run a purge

1. Open your Plex server in MUM, open its **Users** page and choose **Purge**.
2. **Criteria:** enter the number of days without a play. Then choose who is left out:
   - **Exclude users who share back** keeps people who share their own Plex server with you.
   - **Exclude whitelisted users** keeps people with purge protection.
   - **Ignore creation date for users who never streamed** also lists people who joined recently but never played anything. Keep it off to give new people time.
3. **Review:** see who was found and clear anyone you want to keep.
4. **Confirm.** Each person is checked once more just before they're removed.

Nothing is removed before the last step, so you can use the first two just to look.

## On other servers

Purges work with Plex only. For other servers, look at when people were last seen on **Settings → Users & Access → People** and [turn their access off](../change-access/#turn-access-off-for-a-while).
