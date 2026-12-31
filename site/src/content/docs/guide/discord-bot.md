---
title: Show your servers in Discord
description: Run MUM's Discord bot, which shows your servers and streams, takes requests and lets people report problems.
---

MUM has its own Discord bot. It keeps one message in a channel up to date, with the servers, streams, libraries and downloads you choose. It can also show numbers as channels in Discord's sidebar, and let people [request titles](#take-requests-in-discord) and [report problems](#report-a-problem). The bot runs inside MUM, so there's nothing else to install. It's off until you turn it on.

The bot connects out to Discord. It also works when MUM can't be reached from the internet.

## Set up the bot

1. In MUM, open **Settings → Integrations → Discord** and choose the **Bot** tab.
2. Choose **Open the Developer Portal**. Pick your application there, or make a new one. If you already use Discord to sign in, you can use the same application.
3. In the portal, open **Bot**, choose **Reset Token** and copy the token.
4. Paste it in MUM and choose **Check and save**. MUM checks the token with Discord and never shows it again.
5. Choose **Add to Discord** and pick your Discord server. You need permission to manage that server.
6. Back in MUM, choose **Turn on the bot**.

The bot can also [add guests to your Discord server](../discord-community/#add-people-to-your-discord-server-automatically) when they use an invite.

Treat the token like a password. Anyone who has it can use your bot.

## Turn on the live message

1. Turn on **Live Message** and choose a **Channel**. If you just added the bot, choose the button beside the list to read the channels again.
2. Under **What Discord Shows**, choose the media servers in the **Live message** column. Open a server to choose its libraries.
3. Choose the statistics in the same column.
4. Save.

The message appears in the channel within a moment. MUM edits it once a minute instead of posting new ones. If someone deletes it, MUM posts it again.

| Statistic | What the message shows |
| --- | --- |
| Online or offline | Each chosen server, and since when it's offline |
| Streams | How many streams there are, and what's playing |
| Transcoding | How many of those streams are transcoding |
| Bandwidth | How much bandwidth the streams use together |
| Library totals | How many items each chosen library has |
| Downloads from Arr apps | What your Arr apps are downloading, and how far along it is |
| Statistics button | A button that opens what was played on the chosen servers |

If a lot is going on, the message shows the first few and says how many more there are.

## Use the buttons

Everyone who can read the channel can press the buttons under the message. Only the person who presses one sees the answer.

- **Statistics** shows the plays, the time played, how many people played something, the most played titles and the plays by weekday. Choose **7 days**, **30 days** or **90 days**. The button is there when you choose **Statistics button** under **What Discord Shows**.
- **My statistics**, inside Statistics, shows the same for your own plays. Link your Discord account first: in MUM, open **Account Settings** and choose **Linked accounts**.
- **Stream 1**, **Stream 2** and so on show the server, quality, player and position of a stream. There's one for each stream in the message when you choose **Streams**.

### Stop a stream

**Stop stream** appears in a stream's details for people who may stop it. They need to:

- link their Discord account in MUM
- have the **Stop Streams** permission
- have a higher role than the person watching, unless it's their own stream

MUM asks again before it stops the stream. The person watching sees a short message, if their server can show one. MUM checks the permission at every press, and it doesn't ask for an authenticator code in Discord. Give **Stop Streams** only to people whose Discord account you trust.

## Turn on statistics channels

Statistics channels are locked channels in Discord's sidebar with a number in their name, such as **Streams: 2**. Nobody can join them.

1. Turn on **Statistics Channels** and choose the **Discord server**.
2. Choose a layout. **One category for everything** adds the numbers of your servers together. **One category for each server** keeps them apart.
3. Under **What Discord Shows**, choose servers, libraries and statistics in the **Statistics channels** column. The card shows which channels MUM will create.
4. Save.
5. If MUM says that the bot may not make channels, choose **Give access** and add the bot to the same Discord server again. That gives it **Manage Channels** and **Connect**.

Discord limits how often a channel can be renamed, so a number changes at most every 10 minutes. For numbers by the minute, use the live message.

MUM only changes the channels it made itself. You can move a category, or hide it from people in Discord. If you delete a channel there, MUM makes it again within 10 minutes. To remove one for good, take away its choice in MUM.

## Take requests in Discord

People can ask for movies, shows and music with `/request`, without opening MUM. First turn on requests in MUM, and connect an Arr app. See [Discover](../discover/).

1. Turn on **Requests** and choose the **Discord server**.
2. Under **Where people can request**, choose a channel or **Any channel**.
3. Under **Where helpers approve**, choose a channel that only your helpers can see, or **Nowhere, only in MUM**. It has to be another channel than the one people request in.
4. Turn on **Report problems** if people may also use [`/issue`](#report-a-problem).
5. Save.

### Ask for a title

1. Type one of these commands and send it:

   | Command | What it finds |
   | --- | --- |
   | `/request movie` and a title | Movies |
   | `/request show` and a title | Shows |
   | `/request music` and an album, with or without the artist | Albums and EPs |

2. MUM shows the results, five to a page, with their picture and whether you already have them. Use **Next page** and **Previous page** to see more.
3. Choose the button with the title's name. You see more about it, such as its rating and length, and how much you can still request. **Back to results** returns to the list.
4. Choose **Request**. For a show, request every season or choose some from the menu.

If there's only one result, it opens right away. A title's name leads to its page at TMDB or MusicBrainz. The commands only offer the kinds MUM takes requests for.

If someone else already asked for a title, choose **Notify me**. You get the same messages as they do, and MUM doesn't tell either of you who the other is.

To get exactly the title you mean, use its [number](../discover/#search-by-number) instead of its name, such as `/request movie tt0133093`.

Only the person who asks sees this. When the request is approved, declined or ready, the bot sends them a direct message. MUM's own notifications keep working as well.

People need to link their Discord account first: in MUM, open **Account Settings** and choose **Linked accounts**. That works once you've [connected Discord](../discord-community/#connect-discord). Their [permissions](../discover/#who-may-request) and [request limits](../request-limits/) are the same as in MUM. Requests of people with automatic approval go straight to the Arr app.

4K can only be requested in MUM.

### Report a problem

With **Report problems** on, people can say that something is wrong with a title:

1. Type `/issue movie`, `/issue show` or `/issue music` and the title, and send it. MUM only shows titles that are on your media servers.
2. Choose the button with the title's name. A form opens.
3. Choose what the problem is with and describe it. For a show, add the season and episode if it's only there.
4. Under **Who can see it**, choose whether everyone who can view issues may read it. Then send the form.

It becomes an [issue](../issues/) in MUM, where you answer it. People need a linked Discord account and the **Report Issues** permission.

### Approve a request

Every new request that waits for a decision appears in the helpers' channel, also when it was made in MUM. It shows the title, who asked and which Arr app it goes to. Choose **Approve** or **Decline**. The message then says who decided, also when someone decides in MUM.

To approve or decline, a helper needs a linked Discord account and the **Review Requests** permission. Everyone else who presses a button only sees that they can't. To choose other options, give a reason or block a title, use [MUM](../approve-requests/).

Requests from before you chose the channel stay in MUM.

## Announce maintenance

Before you restart, move or update a media server, tell people that it's away on purpose:

1. Turn on **Maintenance** and choose the media servers. Only servers that Discord already shows are listed.
2. Add a **Reason** if you like, such as "Moving to a bigger disk."
3. Choose an **Expected end** if you know it.
4. Save.

Within a minute, the live message shows the servers as under maintenance instead of offline, with the reason and when they should be back. Everyone sees the time in their own time zone. In statistics channels, **Online or offline** changes to **Maintenance**. Because of Discord's limit on renaming, that can take up to 10 minutes.

Maintenance turns itself off at the expected end. A server that is still away then shows as offline. Without an end, turn it off yourself when you're done.

This only changes what Discord shows. The servers keep working as they do, and your [notifications](../notifications/) and [messages in Discord](../discord-notifications/) still tell you when one goes offline.

## What people in the channel can see

Everyone who can read the channel sees the message, so it only shows what you chose:

- Servers and libraries you add later stay hidden until you choose them.
- Streams have no names. **Show who is watching** adds people's MUM names. Tell them before you turn it on.
- **Maintenance** shows the names of the servers you choose there, and your reason.
- Statistics count everything played on the chosen servers, also from libraries you didn't choose. They show titles, but never who played them.
- IP addresses, places and the names of people's devices are never shown.

If the message is only for your helpers, use a private channel and give the bot access to it.

Statistics channels show only server names, library names and numbers. Everyone in the Discord server can see them, unless you hide the category.

The helpers' channel shows who asked for what. Keep it private.

## Turn it off

Turn off **Live Message**, **Statistics Channels**, **Requests** or the whole bot and save. MUM removes its message, its channels, or its commands and the messages that wait for a decision. The requests themselves stay in MUM, and so do your choices for next time.

## If it doesn't work

| What you see | What to do |
| --- | --- |
| Discord doesn't accept the token any more | Choose **Reset Token** in the Developer Portal again, then **Change token** in MUM. |
| The bot may not post in this channel | In Discord, give the bot **View Channel**, **Send Messages** and **Embed Links** in that channel. |
| The bot may not make or change channels | Choose **Give access** and add the bot to the same Discord server again. If your Discord server asks moderators for two-factor authentication, the Discord account that owns the bot needs it too. |
| The bot can't find this channel | The channel was deleted or the bot left your server. Choose another channel, or add the bot again. |
| The token can't be read | The file `discord.key` is missing from MUM's [data folder](../install/#where-your-data-is). Paste the token again. |
| MUM takes no requests right now | Turn on requests under **Settings → Discover**, and check that an Arr app takes requests. |
| People can't link their Discord account yet | Choose **Set up Discord sign-in** and [connect Discord](../discord-community/#connect-discord). Until then, only people who linked their account earlier can use the commands. |
| The bot may not post where helpers approve | In Discord, give the bot **View Channel**, **Send Messages** and **Embed Links** in that channel. |
| `/request` or `/issue` isn't in the list in Discord | Commands follow your settings within a minute. MUM only offers what it takes requests for. Restart Discord. If it's still missing, check in Discord's server settings under **Integrations** that people may use the bot's commands. |
| Someone gets no direct messages | Their Discord settings don't allow messages from people on your server. They still see everything in MUM. |
| Buttons or commands say that the interaction failed | In the Developer Portal, open **General Information** and empty **Interactions Endpoint URL**. MUM only gets button presses and commands when no address is set there. Also check that MUM is running. |
| Your channel isn't in the list | The bot can't see it. Give it **View Channel** in Discord, then read the channels again. |

To let a helper set this up, give them the **Discord Bot** permission. See [Roles and helpers](../roles/).

For single events, such as a new request or a server going down, use [notifications in Discord](../discord-notifications/).
