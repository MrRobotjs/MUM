---
title: Roles and helpers
description: Let someone help you run things without giving them everything.
---

A role is a set of permissions you can give to people. Roles also decide who is above whom.

## Make a role

1. Open **Settings → Users & Access → Roles** and create a role.
2. Give it a name and color.
3. Open a category and turn on only the permissions the job needs. **Find a permission** searches all of them.
4. Give the role to people from the role or from their own page.

To check it, ask the helper to open MUM again. They see only the pages their role allows.

A role without permissions is just a label, which can be handy too.

### Manage permissions

Each category starts with a **Manage** permission, such as **Manage Users**. It turns on everything indented below it and nothing else. For a smaller job, leave it off and choose from the ones below it.

### What each category covers

| Category | What a helper can do with it |
| --- | --- |
| Request | Request titles, see, approve or delete requests, and block titles |
| Issues | Report, read, answer or delete issues |
| Users | See people, add them, change their access, link their accounts or delete them |
| Roles | See roles, make or change them, and give them to people |
| Invites | See invites, make or change them, stop them, and finish sign-ups that got stuck |
| Subscriptions | See plans and members, change plans, manage who is on them, and set up payments |
| Streams | See what everyone is watching now, and stop streams |
| History | See everyone's history and the graphs, delete plays, and import older ones |
| Privacy | See the IP addresses and places of streams and plays, and the map |
| Libraries | Browse every library and its statistics, and sync them |
| Media Servers | See servers and their accounts, add, change or remove servers, and set Auto Languages |
| Arr Apps | See the Arr apps, add, change or remove them, and run Keep searching and Stuck downloads |
| Settings | Change MUM's own settings, one part at a time, and see the logs |

A few things still need **Administrator**: the API Docs page, importing requests from Seerr, and sending a request past someone's limit.

### The Settings category

| Permission | What it opens |
| --- | --- |
| General Settings | The app name, the message on the Home page, profiles and the list of badges |
| Sign-in Settings | Who can sign in, and how |
| Discover Settings | Discover, the TMDB key and the default request limits |
| Integrations and Destinations | Signing in with Discord, the key for the map, and where MUM sends messages |
| Discord Bot | The [Discord bot](../discord-bot/) and everything it shows in Discord, also who is watching and who asked for what |
| System Settings | Network, how long people stay signed in, when jobs run, the image cache, and what API Debug records |
| Make Backups | The [Backups](../backup-and-update/) page: seeing the list, and **Back up now** |
| View Logs | The Dashboard with recent activity, and API Debug |

Only the owner can download, restore or delete a backup, or change the backup settings, because a backup holds everything in MUM.

Some things need two permissions:

- Reading or downloading what API Debug recorded needs **View Logs** and **See IP Addresses**, because the records contain addresses.
- Choosing who can sign in with Discord needs **Integrations and Destinations** and **Sign-in Settings**.
- Choosing which Arr apps take requests belongs to **Edit Arr Apps**, not to **Discover Settings**.

### Addresses stay hidden

**See IP Addresses** isn't part of any **Manage** permission. A helper who can see streams or history sees no addresses, no places and no map until you turn it on for them.

## The order matters

Roles are one list, highest first, like in Discord:

- All of someone's roles, and @everyone, decide **what** they can do.
- Their highest role decides **who** they can do it to: only people whose highest role is lower.

For example, someone with a low Helper role that has **Edit Users** and a higher VIP role can edit everyone below VIP. Put the most trusted role at the top, and roles that are only a label near the bottom.

- The **owner** is above everyone and can't be changed by anyone.
- **Administrator** turns on every permission, also ones a later version of MUM adds. Administrators can't delete or deactivate each other. Only the owner can give this permission.
- **@everyone** applies to all people. Use it for things everybody may do, such as requesting movies. It can have the same permissions as a role, but be careful with the ones that manage MUM: every account gets them. It is below every role. With **Edit Users** here, everyone who has a role can edit the people below them, and people without a role can't edit anyone.

Helpers can only give permissions they have themselves, and only to roles below their own. The same goes for what a plan lets its members request. They can't change their own account, the owner or anyone whose highest role isn't below theirs.

:::note[The lock symbol]
Permissions with a lock manage a part of MUM. They work for people who sign in with a MUM password, unless you [let people with admin roles use their media server login](../open-to-others/#how-people-sign-in). If you require an [authenticator app](../authenticator-app/#choose-who-has-to-use-one), they also wait until the person has set one up.
:::

## Examples

| Helper | Permissions |
| --- | --- |
| Handles requests | Review Requests |
| Answers problems | Review Issues |
| Changes who can open what | Edit Users |
| Sorts out who is who | Link Accounts |
| Gives people their roles | Assign Roles |
| Invites friends | Create Invites |
| Keeps track of who paid | Manage Members |
| Watches over streams | Stop Streams |
| Looks after the servers | Edit Media Servers and Sync Libraries |
| Looks after downloads | Keep Searching and Stuck Downloads |
| Writes the message on the Home page | General Settings |

You don't need to add **View Users**, **View Streams** or any other **View** permission to these. The other permissions of that category include it.

**Stop Streams** works only on people ranked below the helper. Administrators can stop anyone's stream.

**Stuck Downloads** lets MUM remove downloads for the person who turned that on. If they lose the permission, MUM stops removing until someone who has it saves the setting again.

**Edit Media Servers** also starts user syncs. When a helper changes a server's address, they have to enter its key again, so the saved key never goes to another address. Administrators don't.

When a helper adds a server, or changes a server's address or key, nobody can sign in with it until an administrator allows it. MUM trusts a server to say who is signing in, and a fake one could let the helper in as someone else. Open **Settings → Media Servers**, choose the service, check the address and choose **Allow sign-in**. The same goes for the client ID, client secret and redirect URL under **Settings → Integrations → Discord**: MUM doesn't use Discord until an administrator allows the change.

Only helpers with **Create Invites** see an invite's link. Others see what it gives and who used it.

For a person to request 4K or music, turn on that permission too. The matching automatic approval permissions send their requests on without waiting for you.

## Give a helper a password

Open the person's page and set a **Local password** of at least 12 characters. Only the owner can do this for someone else.
