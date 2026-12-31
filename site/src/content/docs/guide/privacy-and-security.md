---
title: Privacy and security
description: What MUM keeps, how it's protected and which other services it talks to.
---

MUM runs on your own computer and keeps its data there. It has no account with us, doesn't report how you use it and doesn't check for updates by itself.

## Protect the data folder

To do its work, MUM needs keys that can manage your servers. **Anyone who can read MUM's [data folder](../install/#where-your-data-is), or a backup of it, can use those keys.** Give only yourself access to it. Keep backups somewhere private too, or [protect them with a password](../backup-and-update/#protect-backups-with-a-password).

| What | How it's kept |
| --- | --- |
| MUM passwords | As a hash (Argon2id). The password can't be read back. |
| Sign-ins | As a hash, with the device, address and time, so you can see and end them. |
| Authenticator apps | The secret is encrypted, with its key in a separate file in the same folder. Recovery codes are kept as a hash. |
| Invite links, Plex sign-ins, Stripe key, Discord bot token | Encrypted. The keys for that are separate files in the same folder. |
| Keys for your media servers and Arr apps, and your own TMDB key | Readable in the database. MUM needs them as they are. |
| Discord app secret and webhooks | Readable in the database. |
| Backups | Readable, unless you set a backup password. Then they're encrypted. |

MUM doesn't store the passwords your guests choose in an invite, or the ones people type when they sign in with their media server login. It passes them on to that server.

## What MUM knows about people

- Their names, email addresses and accounts on your servers.
- What they watched and when, on which device and from which address, for the servers that report it.
- Their requests, reported problems and memberships.
- What administrators changed, and when.

Administrators can see this. Helpers see only what their [role](../roles/) allows. Other people see nothing, unless someone shares their [profile](../profiles/).

You're responsible for this information. Tell the people you invite that you can see what they watch.

## What MUM talks to

It always talks to the servers and Arr apps you add. The rest depends on what you use:

| Service | When | What it gets |
| --- | --- | --- |
| Plex (`plex.tv`) | You connect a Plex server or let people sign in with Plex | Sign-ins and changes to who you share with. Also the public address of people who are streaming, to find out roughly where they are. |
| Tofa's cloud | You use Tofa's sign-in | Sign-ins. |
| TMDB and TheTVDB | Discover is on, for movies and shows | Searches and the titles people open, but not who they are. That includes movies and shows in your libraries whose media server has no wide picture. |
| MusicBrainz, ListenBrainz, Cover Art Archive and Lidarr's picture service | Discover is on, for music | Searches and the albums people open, but not who they are. |
| Seerr | You [import from it](../import-from-seerr/) | Nothing about anyone. MUM reads its people, requests and issues, and doesn't keep the API key. |
| Discord | You set up signing in, destinations or the [bot](../discord-bot/) | Sign-ins, the messages you chose to post, and what the bot answers to requests and reports. If you let the bot add guests to your Discord server, MUM also asks Discord to add them. |
| Stripe | You take payments | What's needed to sell a plan. Card details go straight to Stripe. |
| CARTO | You turn on the Live User Map | Which part of the map to draw. |

MUM fetches most pictures itself and passes them on. A few, such as Discord profile pictures, are loaded by the browser. Those services then see the address of whoever is looking.

## A safe setup

1. Finish the [first-time setup](../first-setup/) before MUM can be reached from the internet.
2. Use `https://` through a [reverse proxy](../open-to-others/#over-the-internet), and list only your own proxy as trusted.
3. Use a long password for the owner that you use nowhere else.
4. Set up an [authenticator app](../authenticator-app/), at least for the owner and administrators. You can [require it](../authenticator-app/#choose-who-has-to-use-one).
5. Leave **Allow people with admin roles to sign in with their media server login** off, or require an authenticator app for them.
6. Give helpers a [role](../roles/) with only the permissions they need.
7. Make a separate key for MUM on each server, if the server allows it. You can then remove that one key without breaking anything else.
8. Set **Maximum Uses** or an expiration on invites, and delete the ones you don't need.
9. Leave automatic [backups](../backup-and-update/) on, keep one on another disk, and update regularly.

Other websites can't show MUM inside their own pages, where someone could be tricked into clicking something, unless you [allow a dashboard](../open-to-others/#show-mum-in-a-dashboard) to. A link to MUM always works.

## If something leaked

1. Remove MUM's key on each media server and Arr app, make a new one and enter it in MUM.
2. Change the owner's password. This signs out all of the owner's sessions.
3. Replace your Discord webhooks, the Discord app secret, the Discord bot token and the Stripe key if you use them.

## Report a security problem

Please don't post it publicly. Use **Report a vulnerability** on the [Security tab on GitHub](https://github.com/MrRobotjs/MUM/security).
