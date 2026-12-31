---
title: Run a server for a Discord community
description: Invite members of your Discord server and keep the rest out.
---

You share your servers with the members of a Discord server and want invites to work only for them.

## Connect Discord

You need a [public address](../open-to-others/#set-the-public-address) with `https://` first.

1. In MUM, open **Settings → Integrations → Discord** and copy the **Redirect URL**.
2. Open Discord's [developer portal](https://discord.com/developers/applications) and create an application.
3. Under **OAuth2**, add the Redirect URL and copy the client ID and secret.
4. Paste both in MUM, turn on Discord and save. MUM checks them with Discord.
5. Add your Discord server and its invite link. Make the link one that never expires and has no limit on uses.

The same page has the defaults for new invites, and lets people sign in to MUM with Discord once they've linked it.

## Make the invite

[Create an invite](../invite/) and require membership of your Discord server in its **Discord** section. Guests join your Discord server with its invite link first. Then they go back to the invite and sign in with Discord, and MUM checks that they're a member.

Some guests think they're done once they've joined the Discord server. The invite tells them they aren't, but you can also take that step away.

### Add people to your Discord server automatically

MUM's Discord bot can add guests to your Discord server while they sign in, so they never leave the invite.

1. [Set up the bot](../discord-bot/#set-up-the-bot) with the same Discord application you use for signing in.
2. Open **Settings → Integrations → Discord**. Under your server's invite link, turn on **Add people to the server automatically** and save.
3. Read the line below the switch. If the bot is missing something, the button beside it adds the bot to your Discord server or gives it access. The bot needs Discord's **Create Invite** permission.

**You should see** "Ready. People are added when they connect Discord."

Discord asks guests to approve that they're added. If the bot can't add someone, that person gets your invite link instead. If Discord refuses the bot itself, all guests get the link for ten minutes, or until you fix it and open this page.

Then set the limits:

- **Maximum Uses:** a little more than the number of people you expect
- **Membership Expiration:** for example 90 days, if people should ask again

:::note
MUM checks membership when someone uses the invite. If they leave your Discord server later, their access stays until you change it.
:::

## Share the work

- Make a **Requests** role and an **Issues** role for your moderators. See [Roles and helpers](../roles/).
- Set [request limits](../request-limits/), so a few people don't use everything.
- Post new requests and issues in a private moderator channel, and available titles in a public one. See [Notifications in Discord](../discord-notifications/).
- Let everyone see what's playing and which servers are online with [MUM's Discord bot](../discord-bot/).
- Let people [request titles and report problems in Discord](../discord-bot/#take-requests-in-discord), and approve them there.

## Keep it tidy

Every few months, [remove people who no longer watch](../inactive-people/) to make room for others.
