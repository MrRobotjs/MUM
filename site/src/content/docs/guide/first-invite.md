---
title: Your first invite
description: Send yourself a test invite and see what your guests will see, from start to finish.
---

The quickest way to understand MUM is to invite yourself. You make an invite, use it as a guest would, and find the new person in MUM. At the end you remove the test account again.

## Before you start

- MUM is running and you've finished the [first-time setup](../first-setup/).
- At least one server is connected. For this test use Jellyfin, Emby, Audiobookshelf, Kavita, Komga or RomM. There a guest only needs a new username and password. Plex and Tofa need a second real account.

## 1. Check your server

Open **Settings → Users & Access → People**. You should see the people who already have an account on your server.

If the list is empty, MUM may still be reading the server. If it stays empty, open the server in MUM and choose **Sync users**. [Common problems](../common-problems/#mum-cant-connect-to-a-server) helps when MUM can't reach it.

## 2. Make the invite

1. Open **Invites** and choose **Create Invite**.
2. Under **Servers & libraries**, choose your server. Clear all libraries except one, so you can check later that the choice worked.
3. Under **Limits**, set **Maximum Uses** to 1.
4. Choose **Create Invite**.

**You should see** the new invite in the list, with your server and the one library on it.

## 3. Use it as a guest

1. Click the link on the invite to copy it.
2. Open a private window in your browser and paste the link. In a private window MUM doesn't know you're the owner.
3. Fill in the form with a name you'll recognize, such as `test-guest`, and a password of at least 12 characters.
4. Go through the remaining steps and choose **Get access** at the end.

**You should see** a page that says **You're all set**, with a button that opens the server.

:::note[The link doesn't open?]
The link starts with your **Public Address**, if you set one under **Settings → System → Network**. Check that this address works, or see [Open MUM to other people](../open-to-others/).
:::

## 4. Check the result

1. In MUM, open **Settings → Users & Access → People** and look for `test-guest`.
2. Open your media server and sign in with the new name and password.

**You should see** only the library you picked. On **Invites**, the invite now counts one use, and the link no longer works.

## 5. Clean up

1. On **People**, select `test-guest` and choose **Edit Users**.
2. Under **Server access**, choose to delete the account and save. This also removes it from your media server.
3. If the person is still listed in MUM, choose **Review** on **People** and delete them under **No server access**.

Check the name twice before you delete. It can't be undone.

## What you have now

- An invite that worked from start to finish.
- An idea of what your guests see.
- Proof that the libraries you pick are the ones people get.

## What to do next

1. [Open MUM to other people](../open-to-others/), so your link works outside your home.
2. [Invite someone](../invite/) for real. That page explains the limits and the other choices.
3. [Link accounts together](../link-accounts/) for people who already use more than one server.
4. MUM [backs itself up](../backup-and-update/) every night. Choose a folder on another disk for it, or download a backup once everything is set up the way you like.
