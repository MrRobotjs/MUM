---
title: Invite someone
description: Create a link that sets someone up on the servers and libraries you choose.
---

An invite is a link. Whoever opens it gets accounts on the servers you picked, with the libraries you picked.

## Create the invite

1. Open **Invites** and choose **Create Invite**.
2. Under **Servers & libraries**, choose a server. All of its libraries are selected; clear the ones to leave out.
3. Turn on **Allow Downloads**, **Live TV** or **Allow 4K Transcode** if they should have them. You see only what the server supports.
4. Choose **Create Invite**.
5. In the list, click the invite's link to copy it, and send it to your guest.

MUM says **Invite link copied!** To see what your guest will see, try [Your first invite](../first-invite/).

![The Create Invite window with libraries chosen on two servers](../../../assets/invite.webp)

If you use [Subscriptions](../make-a-plan/), **What it gives** lets you offer **Plans** instead of servers you choose. The guest then picks a plan.

## Find and manage your invites

Search **Invites** by path, plan or server. The buttons beside it choose which ones you see, and each shows how many there are:

- **Working**: people can join with them now.
- **Not working**: disabled, expired, used up, or without a server that takes new members. The card says which.
- **Archived**: put away. Their links no longer work, but their history is kept.

The button at the end switches between cards and a table. MUM remembers your choice in this browser.

Click cards, or tick rows in the table, to change several invites at once. A bar shows what you can do with them: **Enable**, **Disable** or **Archive**. Under **Archived** you can **Delete permanently**, which also deletes their history. People who already joined keep their accounts.

## See what’s included

Guests can see library names and counts before signing in to a media server. **Included libraries** shows the first five libraries on the server's step. Choose **Show all** to see the rest. This works with or without a subscription.

When comparing plans, select a server on a plan card to see its libraries and the number of items in each. RomM lists platforms instead. Opening another server closes the first one on that card. You can keep a server open on each plan to compare them.

Counts come from the last library or catalogue sync. A missing number means the count is unknown. A zero means the server reported an empty library. TV libraries count shows, Kavita and Komga count series, and RomM counts ROMs.

## Limit the link

Everything under **Limits** can stay empty.

| Setting | What it does |
| --- | --- |
| Invite Expiration | The link stops working after this. Empty means never. |
| Maximum Uses | How many people can use it. Empty or 0 means no limit. |
| Membership Expiration | When the access they got ends. |

:::tip[Give the link a name you can say out loud]
Under **Link**, a custom path such as `movie-night` replaces the long random one. It's also easier to guess, so set a maximum number of uses.
:::

## Ask for Discord

With [Discord set up](../discord-community/), an invite can require the guest to link a Discord account, or to be a member of your Discord server. MUM can [add them to it](../discord-community/#add-people-to-your-discord-server-automatically) while they sign in.

## Protect them from cleanups

**Grant Purge Whitelist** under **Protection** keeps the people who use this invite out of [inactivity purges](../inactive-people/).

## What your guest sees

At the top, the page says that they don't have access yet and which steps are left. It goes on saying so until the last step is done.

1. They open the link and see what they'll get.
2. If the invite asks for Discord, they choose **Continue with Discord**. Discord opens in its own window, which closes by itself afterwards.
3. They choose a username, email and password. One set can be used for every server, or a different one for each. For Plex they sign in with their Plex account instead, in a window that closes by itself. For Tofa they only give the email its invitation should go to.
4. If Plex is all the invite gives, it finishes as soon as Plex is connected. Otherwise they choose **Get access**, or pay for their plan.
5. MUM sets up each server and shows **You're all set** with a button to open it. MUM can accept the Plex invitation for them when it can verify their account, the sender and the exact server. If the invitation stays pending, they can accept it in Plex or from Plex’s email. Tofa sends its own invitation to the email they gave, and they get access once they accept it.

They also get a MUM account. If you [let users sign in with their media server login](../open-to-others/#how-people-sign-in), they can use it to request titles, see their membership and more.

## When a Plex invitation is pending

In **Settings → Users & Access → People**, a **Pending** badge means the person still needs to accept a server invitation. Open their server account to see which invitation is pending. The badge clears after the person accepts and MUM syncs the server. Their MUM sign-in can already be active.

Plex sometimes shows only the server name and library count on a pending invitation. MUM then looks up which server it is in your list of pending shares on Plex. If Plex doesn't give a clear answer there either, the invitation stays pending. Other people can still sign up, and you can still check whether a different account was removed.

If the person signing up already has a pending invitation and MUM can't tell which server it covers, MUM stops for review to avoid sending a duplicate. Check **Manage Library Access** in Plex before trying again. A server name alone doesn't confirm which server was shared.

## Check a cancelled sign-up

Open the invite's **Sign-ups** and select **Cancelled** beside the account. A cancelled sign-up stays in the history and no longer counts toward the invite limit.

- **No further action needed** means MUM stopped before requesting access. The person can try again with an active invite.
- **Check access before trying again** means a request may have reached a server. Check the listed servers for access or pending invitations first. For Plex, open **Manage Library Access**. A delayed request can still finish after the last check.

Expand **Technical details** for more context. Closing the dialog leaves access unchanged.

## See who signed up

On **Invites**, choose **View sign-ups** on a card, or open **Detail** in the table and choose **Sign-ups**. You need **View Invites**. The newest sign-up comes first. Search by name, or choose which ones to show:

- **Completed**: their access is set up.
- **Not finished**: still in progress, waiting for payment or cancelled.
- **Needs review**: something went wrong. With **Settle Sign-ups** you can select it to see what happened.

## See who visits an invite

Open the invite as above and choose **Traffic**. The graph refreshes every 15 seconds while visible. Choose **24 hours**, **7 days**, **30 days** or **All time**. Hover over or tap a bar for its numbers. Times follow your account's display settings.

- **Page views** counts visible openings of the invite page, including reloads. Opening it yourself counts too. MUM filters common bots and link previews. Viewing the page doesn't use up a place.
- **Visitors** estimates how many browsers opened the page. A browser counts once in each bar it visits and once in the total. **Returning visitors** counts browsers seen in two or more 15-minute blocks starting at least 30 minutes apart within the selected period.
- **Started** counts sign-ups that MUM accepted for processing, including those waiting for payment. **Completed** shows how many of those sign-ups have finished. Both appear under the date the sign-up started. **Sign-ups** shows how each one went.
- **Conversion** is the percentage of visitors who completed a sign-up started in the selected period. If there were no recorded visitors, the rate is unavailable.

MUM stores a random ID in the browser for each invite. The traffic history uses a hash of that ID and keeps no IP addresses. Switching devices, clearing site data or blocking storage can make a return visit count as a new visitor. Earlier sign-ups may appear without any recorded visits. Archiving keeps traffic history. Permanently deleting the invite removes it.
