---
title: Stuck downloads
description: Clear downloads that stopped moving and look for another release.
---

A download with no one sharing it can sit in the queue for weeks. MUM can notice that, remove it and ask for a different release.

Set it up for each app under **Arr Apps**.

## How it decides

MUM looks at the queue regularly. A download that made no progress, or that the app calls stalled, gets a strike. Progress clears the strikes. Enough strikes in a row and it counts as stuck.

| Setting | At first |
| --- | --- |
| Checks in a row | 3 |
| Check every (minutes) | 10 |
| Leave new downloads for (minutes) | 120 |
| Leave downloads above (GB) | 25 |

Paused, queued and finished downloads are never counted.

## Try it first

**Dry run** is on at first. MUM then only lists what it would remove. Watch the list for a few days, and turn Dry run off when you agree with it.

## After removing

With **Search again** on, the release is blocked in the app and the app looks for another one. If the same download comes back within 7 days, it's removed right away.

## Failed imports

Sometimes a download finishes but the app can't add it, for example because the file has the wrong name. MUM always lists these. It removes them only if you turn on **Failed imports**. It's often better to look at them yourself.
