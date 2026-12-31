---
title: First-time setup
description: Create the owner account and connect your first server with MUM's setup wizard.
---

The first time you open MUM, a short wizard asks for the things it needs. Until you finish it, every page leads back there.

## 1. Create the owner account

Choose a **Username** and **Password**. This is the owner: the one account that can do everything and that nobody else can change.

If you have a Plex account, you can link it here with **Link Plex Account**. You can also do that later.

:::caution
Finish the wizard before you open MUM to the internet. Until the owner account exists, whoever opens the page first can create it.
:::

## 2. Add your media servers

Choose a media service, such as Plex or Jellyfin, turn it on and add your server's address and key. [Add a media server](../add-a-server/) explains each field and [where to find the key](../add-a-server/#find-the-key).

You only need one server to continue. The rest can wait.

## 3. Name it

- **Application Name** is what people see at the top of MUM and on invites. Use something they recognize.
- **Public Address** is the address people outside your home use, such as `mum.example.com`. MUM puts `https://` in front. Leave it empty if you don't have one yet. You can set it later under **Settings → System → Network**.

## After setup

MUM opens its dashboard and reads the users and libraries from your servers. With a large server the first time can take a while.

A good order from here:

1. Open **Settings → Users & Access → People** and check that everyone is there.
2. Try [Your first invite](../first-invite/) to see how it all works.
3. [Link accounts together](../link-accounts/) for people who use more than one server.
4. [Open MUM to other people](../open-to-others/) if they should use it too.
5. [Invite someone](../invite/).
