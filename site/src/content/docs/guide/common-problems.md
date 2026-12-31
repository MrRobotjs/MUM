---
title: Common problems
description: Fixes for the things that most often go wrong.
---

## MUM can't connect to a server

- Open the server's address in a browser on the computer MUM runs on. If that doesn't work, MUM can't reach it either.
- In Docker, don't use `localhost`. Use the computer's own address, such as `192.168.1.10`.
- Check `http` or `https` and the port.
- [Make a new key](../add-a-server/#find-the-key) on the server and enter it in MUM. An administrator has to make it.

## The page doesn't open

- Is the port already in use? In Docker, change the left number: `"5700:5699"`.
- Without Docker, MUM answers only on its own computer at first. See [Open MUM to other people](../open-to-others/).
- If MUM doesn't start after you changed `mum-config.json`, read its window or log. It names the mistake.
- If you can't reach MUM after a change under **Settings → System → Network**, correct it in [the file](../startup-options/#the-file) and restart MUM.

## People can't sign in

- If a helper added the server or changed its address or key, an administrator has to allow it first. Open **Settings → Media Servers**, choose the service and choose **Allow sign-in** on the server.
- Invited people use their media server login. Turn on **Allow users to sign in with their media server login** under **Settings → Users & Access → General**.
- People with admin roles need their MUM password, unless you turn on **Allow people with admin roles to sign in with their media server login** there.
- Someone signed in but can't manage anything? If you [require an authenticator app](../authenticator-app/#choose-who-has-to-use-one), they have to set one up first.
- If signing in works with `https://` but not with `http://`, **Secure Cookies** is on. To sign in at a local `http://` address too, turn it off under **Settings → System → Network** and restart MUM. Visits over `https://` [stay secure](../open-to-others/#tell-mum-about-the-proxy) once MUM trusts your proxy.
- After too many wrong tries MUM makes people wait. Behind a proxy, [tell MUM about it](../open-to-others/#tell-mum-about-the-proxy), or everyone shares one count.

## Signing in with Discord fails

- The Redirect URL in Discord's developer portal must be exactly the one MUM shows.
- Set **Public Address** under **Settings → System → Network**. It has to start with `https://`.

## People join Discord but never get access

Joining your Discord server is only one step of an invite that asks for it. Ask them to open the invite again and follow the step marked **Do this now**. To spare the next guests that step, let MUM [add them to your Discord server](../discord-community/#add-people-to-your-discord-server-automatically).

## A guest can't be added to the Discord server

Open **Settings → Integrations → Discord** and read the line under **Add people to the server automatically**. If it says **Ready**, the problem is with that person: Discord refuses people who are banned there or are in too many Discord servers.

## The Discord bot doesn't show anything

Open **Settings → Integrations → Discord → Bot**. MUM says there what's wrong. See [what to do about it](../discord-bot/#if-it-doesnt-work).

## Pages don't update by themselves

Your proxy has to pass on WebSockets. The nginx example in [Open MUM to other people](../open-to-others/#over-the-internet) shows the lines you need. Caddy does it by itself.

## Someone appears twice

They have accounts that aren't linked yet. See [Link accounts together](../link-accounts/).

## A new library or person is missing

Open the server in MUM and choose **Sync users** or **Sync libraries**. Under **Settings → System → Jobs** you set how often that happens by itself.

## A request stays on Searching

The Arr app hasn't found a release. Open the title in the app and search there to see why. [Keep searching](../keep-searching/) tries again regularly.

## Read the log

Docker: `docker compose logs -f mum`. Without Docker, it's in MUM's window. For more detail, set **Log Level** to **Debug** under **Settings → System → Info**.

## Ask for help

Join the [Discord server](https://discord.gg/QGHQWpGNgX) or [report a problem](https://github.com/MrRobotjs/MUM/issues/new). Say which version you have (see **Settings → System → Info**) and what you expected. Remove names, email addresses and keys from logs and pictures first.
