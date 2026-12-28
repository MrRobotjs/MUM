---
title: Bring in old history
description: Import plays from before you started using MUM.
---

Plex, Jellyfin, Emby and Audiobookshelf keep their own history. MUM can read it, so **History**, the **Dashboard**'s activity and [inactivity purges](../inactive-people/) start with what already happened. If you ran Tautulli beside Plex, MUM can bring in its history too, with more details.

## Import from the server

1. Open **Settings → Media Servers** and choose the service.
2. On the server's card, choose **Import History**.
3. Start the import. A large server can take a while, and you can keep using MUM meanwhile.

A helper with the **Import History** permission who can't open **Media Servers** finds the button on the server's own **History** page instead.

The import only reads from the server. Running it again adds only plays MUM doesn't have yet.

## Import from Tautulli

Tautulli's plays also say how long someone watched, what they played it on and how it was streamed.

1. Open **Settings → Media Servers → Plex** and choose **Import History** on the server's card.
2. Choose **Import from Tautulli**.
3. Tell MUM where the history is:
   - **Connect to Tautulli** if it's running. Enter its address and its API key, which you find in Tautulli under **Settings → Web Interface**. MUM uses the key once and doesn't save it.
   - **Choose a database file** if it isn't. Take the newest backup from Tautulli's `backups` folder (a `.zip` file is fine as it is), or `tautulli.db` after stopping Tautulli.
4. Choose **Check**. A bar shows how far MUM is. Tautulli first makes a copy of its history, which can take a few minutes. Then MUM shows what it found. Nothing is imported yet.
5. If it looks right, choose **Import plays**.

Good to know:

- The history must come from the same Plex server. MUM refuses one from another server.
- Nothing is counted twice. MUM's own recordings stay as they are, and a play you already imported from Plex gains Tautulli's details.
- A play that was stopped and resumed comes in the way Tautulli groups it, as one play.
- People are matched by their Plex account, not by name. Plays by someone MUM doesn't know are kept and appear if their account is added.
- MUM only reads from Tautulli, and deletes its copy of the database afterwards.

## What to expect

- Plays from a server's own history have fewer details than plays MUM saw itself, for example no quality or device. That's why they aren't in **Graphs**. Plays from Tautulli are.
- A play belongs to a server account. [Link accounts](../link-accounts/) to see one person's plays together.
- Servers don't keep everything. Someone's plays may be gone if the server already removed them.
- Tofa, Kavita, Komga and RomM have no history MUM can bring in.
