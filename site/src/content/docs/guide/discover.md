---
title: Set up Discover
description: Let people browse movies, shows and music and ask for what's missing.
---

Discover is where people browse titles, see what you already have and request the rest.

![Discover with posters for movies and shows](../../../assets/discover.webp)

## Turn it on

1. [Connect Radarr, Sonarr or Lidarr](../connect-arr-apps/). Radarr gets movies, Sonarr gets shows and Lidarr gets albums.
2. Open **Settings → Discover** and turn on **Discover**. People can now browse.
3. Turn on requests.
4. Decide who may request what. See below.

**You should see** **Discover** in the menu, with rows of titles. Titles you already have show that they're available.

You can use Discover without requests, just to show people what's there.

## Who may request

Requesting is a permission, with separate ones for movies, series, 4K and music. To let everybody request movies and series, turn those on for **@everyone** under **Settings → Users & Access → Roles**.

For each kind there is also an automatic approval permission. Requests from people who have it go straight to the Arr app. Everyone else's wait until [someone approves them](../approve-requests/).

:::tip[Start small]
4K files are large and one request for an artist's albums adds up quickly. Give those permissions to a few people first.
:::

## What people do

1. Open **Discover** and search or browse.
2. Open a title and choose to request it. For shows they pick seasons, for music single albums.
3. Follow it under **Requests**, or get a [notification](../notifications/) when it's ready.

It works the same way on a phone. People can also [request titles in Discord](../discord-bot/#take-requests-in-discord), if you set up the bot.

## Search

The search box on **Discover** looks through movies, shows and music together. On **Movies**, **TV Shows** and **Music** it looks only through that page's titles.

The box above a movie, show or person's page searches where you came from. Opened from **Movies** or **TV Shows**, it says so and takes you back there with your search. Otherwise it searches all of Discover.

On **Movies** and **TV Shows**, a search keeps these filters: genres, release dates, score, number of votes and original language. The others, and the sort, are dimmed until you clear the search. The closest matches always come first.

With a strict filter there may be few matches. MUM checks the closest 60 titles, or up to 100 when the search has no more than that, then asks whether to look further.

### Describe what you want

On **Movies**, **TV Shows** and the page of a genre you can also type what you're looking for instead of a title. Click the empty search box to see three examples, and pick one to try it. More you can type:

| Type | To find |
|---|---|
| `80s horror rated 7+ no anime` | Horror from the 1980s with a score of 7 or more, without anime |
| `korean thrillers since 2015` | Thrillers made in Korean, from 2015 on |
| `romantic comedies` | Titles that are both; type `romance or comedy` for either |
| `comedies under 2 hours` | Comedies of up to two hours |
| `movies about time travel` | Movies TMDB lists under time travel |
| `batman from the 90s` | Titles named Batman from the 1990s |

A line above the results says what MUM understood. If you meant a title, choose **Search for these exact words**. Filters you picked stay on, and the sort works too unless you typed a title. MUM only knows English words here.

## Browse by genre

At the top of **Movies** and **TV Shows** is a row of genres. Choose one to open its page, with rows for:

- what is trending this week
- the top 10 on each streaming service
- new titles with good ratings
- smaller styles, such as heists or haunted houses
- the highest rated of all time

The search box at the top of the page looks only inside the genre, and the results take the place of the rows. You can type a title or [describe what you want](#describe-what-you-want), such as `movies from the 90s`. If the genre doesn't have it, choose **Search all movies** or **Search all TV shows**.

**See all** beside a row opens its whole list on **Movies** or **TV Shows**, where you can sort and filter it further. A row with nothing in it is left out.

Below the rows is everything in the genre, most popular first. More loads as you scroll. Choose **Sort and filter** to open the same list on **Movies** or **TV Shows**, with the sort and filters ready to change.

### Music genres

**Music** has the same row of genres at the top. A genre's page has rows for:

- the most played albums of this week
- new ones: out since last year and played the most this year
- the favourites of all time
- each decade with at least 10 albums, such as 90s rock

Below them is every album of the genre among the 1,000 most played releases of this week. **See all** beside a row and **Sort and filter** open the list on **Music**, and the search box looks only inside the genre.

The first genre opened after MUM starts fills in row by row and can take a minute or two, because MUM reads ListenBrainz's charts slowly to stay within its limit. After that, genres open quickly. Genres with few albums in the charts, such as country, have fewer rows. Reggae and Latin have too few for a page, but you can still pick them in the [filters](#sort-and-filter).

## Popular on streaming

Below the genres is a top 10 for each streaming service, starting with Netflix. Pick another service to change the row.

- The order is how popular each title is on TMDB, so it can differ from a service's own top 10.
- MUM shows the services of [your country](#your-country). A service that has none in your country has no tab.
- The row is hidden while you search or filters are on.

## Best new releases

Under the streaming row are the best new movies or shows, most popular first. They came out in the last year and have a score of 7 or more on TMDB, from at least 300 votes for a movie or 100 for a show.

**See all** opens the whole list with those filters on, so you can change them. To go back to all movies or shows, choose the filter button, then **Clear All** and **Show Results**.

## Your country

Your country decides which streaming services and age ratings Discover shows. MUM takes it from your timezone, which follows your device unless you picked another one.

To choose it yourself:

1. Open **Account Settings → Preferences**.
2. Under **Time & region**, pick your **Country**. **Automatic** goes back to your timezone's country.
3. Choose **Save**.

A timezone without a country, such as UTC, counts as the United States.

## Sort and filter

**Movies**, **TV Shows** and **Music** have a filter button beside the search box. The number on it says how many filters are on. Every genre, language or service you pick counts, and a range of dates counts once.

1. Choose the button, then pick a tab, such as **Sort**, **Genres** or **Release**. A dot marks the tabs you changed.
2. Choose **Show Results**. Nothing on the page changes before that, and closing the dialog drops your picks.

- **Genres:** pick a genre once to show it, twice to hide it and a third time to clear it. A title with at least one of the genres you show is enough. For movies and shows, choose **All** under **Match** to see only titles that have every one of them.
- **Anime** is among the genres of movies and shows. TMDB has no such genre, so MUM shows animation made in Japanese. Hiding it leaves out what TMDB marks as anime, so a lesser-known title can still slip through.
- **Release**, for movies and shows: **Out now** means the release date has passed, not that you can stream it. Pick a decade, or two to include everything between them, or set exact dates.
- **Release**, for music: pick a decade, or two to include everything between them.

**Clear All** takes off every filter and keeps the sort. While you search for music there is no **Sort** tab, because a search lists the most played albums first.

## Search by number

Some titles share a name. To find exactly one, search for its number, or paste the address of its page:

| Kind | What you can search for |
| --- | --- |
| Movies | `tt0133093` (IMDb), `tmdb:603`, or the address of its page at IMDb or TMDB |
| Shows | `tt0944947` (IMDb), `tmdb:1399`, `tvdb:121361`, or the address of its page at IMDb or TMDB |
| Music | The MusicBrainz ID of the album, or the address of its page at MusicBrainz or ListenBrainz |

A number alone, such as 1917, is searched as a name. For TMDB and TVDB, type the name of the site and a colon before it.

## Where the information comes from

Movies and shows come from TMDB. The Docker image and the downloadable files have a key built in. If you built MUM yourself, there may be no key, and Discover searches through Radarr and Sonarr instead. You can add your own free key under **Settings → Integrations**. Music comes from MusicBrainz and ListenBrainz, and album covers from the Cover Art Archive.
