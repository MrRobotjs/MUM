---
title: Notifications in Discord
description: Post events such as new requests or a server going down to a Discord channel.
---

A destination is a Discord channel MUM posts to. You can have several, for example one for requests and one for server problems. For one message that always shows how your servers are doing, use the [Discord bot](../discord-bot/).

## Get the webhook from Discord

1. In Discord, open the channel's settings, then **Integrations → Webhooks**.
2. Create a webhook and copy its address.

Treat the address like a password. Anyone who has it can post in that channel.

## Add the destination

Open **Settings → Destinations** and add one. It has five parts:

| Part | What you set |
| --- | --- |
| Configuration | The webhook, the name and picture it posts with, and how the message looks. |
| Triggers | Which events post a message. |
| Conditions | Only post events that match, such as one person, one library or only transcodes. |
| Text | The title and message for each event. |
| Test | Sends a sample message. |

Save it, then send a test. MUM says **Test message sent**, and the message appears in the channel.

## Events you can choose

- **Playback:** start, stop, pause and resume.
- **Media server:** a server went down or came back.
- **Requests:** waiting, approved, declined, available or failed.
- **Issues:** someone reported a problem.
- **Invitations:** someone used an invite.

:::caution[Think about who reads the channel]
Playback messages tell everyone in the channel who watches what. Keep those in a private channel.
:::
