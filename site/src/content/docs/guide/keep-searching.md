---
title: Keep searching
description: Look for missing titles and better versions at a pace your indexers can live with.
---

Arr apps notice new releases by themselves, but they don't go back to look for older titles that are still missing. Keep searching does that, a few titles at a time.

It's off until you turn it on for an app under **Arr Apps**.

## Three kinds of search

| Search | Looks for | At first |
| --- | --- | --- |
| Missing | Titles you don't have yet | On, once Keep searching is on |
| Cutoff | Titles whose file is below the quality you want | Off |
| Upgrade | An even better release of titles that are already good enough | Off |

Start with Missing alone. Add the others when it has caught up.

## The pace

These are the settings of the missing search:

| Setting | At first | What it does |
| --- | --- | --- |
| Batch Size | 2 | Titles searched in each run. |
| Sleep (minutes) | 30 | The wait between runs. |
| Hourly Cap | 4 | The most searches in one hour. |
| Cooldown (days) | 14 | How long a title rests before it's searched again. |
| Post-Release Grace (hrs) | 6 | Gives a new release time to appear. |

:::caution[Raise these slowly]
Indexers limit how much you may search, and some ban accounts that search too often. The first settings are gentle on purpose.
:::

## Choose when it runs

**Allowed Search Window** keeps searches to certain hours, such as `22:00-06:00`. It uses the clock of the computer MUM runs on. In Docker, set `TZ`.

You can also leave out titles by tag, stop while the download queue is full, and choose whether titles come up at random or in order.

## What it did

The page lists each run. *Nothing to search* is good news: everything is either there or resting. *Hourly limit reached* and *outside the window* mean MUM is keeping to your settings.
