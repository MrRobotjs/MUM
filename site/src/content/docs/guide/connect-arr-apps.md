---
title: Connect Radarr, Sonarr or Lidarr
description: Add your Arr apps so MUM can send them requests and watch over their downloads.
---

MUM works with Radarr for movies, Sonarr for shows and Lidarr for music. You can add several of each, for example a second Radarr for 4K.

## Add an app

1. Open **Settings → Arr Apps** and choose **Add app**.
2. Choose the type and give it a name.
3. Enter the address MUM can reach it at, such as `http://192.168.1.10:7878`.
4. Paste the API key. You find it in the app under **Settings → General**.
5. Test the connection. **You should see** **Connected** with the app's name and version.
6. Add it. The app then appears under **Arr Apps** in the menu.

**Link address** is optional. It's the address your browser uses to open the app, if that's a different one.

## Choose how requests are added

| Setting | What it does |
| --- | --- |
| Quality profile | The quality the app looks for. |
| Root folder | Where files go. |
| Minimum availability | When Radarr starts to look for a movie. |
| Series type, season folders | How Sonarr sorts a show. |
| Metadata profile | What Lidarr counts as an album. |
| Tags | Added to everything MUM sends. **Tag requests** marks who asked for it. |
| Search when added | Start looking right away. |
| 4K app | This app gets the 4K requests. |
| Takes requests | Turn off to watch over the app without sending it requests. |

## See how it's doing

**Arr Apps** in the menu shows each app: what it's downloading, what's missing and whether it's online. From there you also set up [Keep searching](../keep-searching/) and [Stuck downloads](../stuck-downloads/).
