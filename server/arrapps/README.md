# Arr app modules

Each Arr app MUM works with (Radarr, Sonarr, Lidarr) is a Go package here. A module talks to its app over HTTP and returns plain data. MUM's core does everything else: settings, Keep searching, Stuck downloads, request approvals, the database and the API. Modules are compiled into the executable; there is no plugin loading.

```
arrapps/
  arrapp/   the connection, the download queue, the Wanted lists, tags and shared types
  radarr/   movies
  sonarr/   series, seasons and episodes
  lidarr/   artists and albums
```

## How the core uses a module

`server/arr_registry.go` holds the one list of modules (`arrModules`). The core connects with `newArrClient(kind, …)` and checks what the app can do with type assertions against the small interfaces in the same file.

| Interface | Methods | What it enables |
| --- | --- | --- |
| `arrClient` | from `arrapp.Client`, which every module embeds | connection test, health, download queue, Stuck downloads, missing and cutoff searches |
| `libraryUpgrades` | `Upgrades` | upgrade searches, reading the whole library |
| `seriesUpgrades` | `MonitoredSeries`, `Episodes` | upgrade searches, some series at a time |
| `arrLookup` | `Lookup` | searching for movies and shows on Discover without TMDB |
| `arrRequests` | `Find`, `Describe`, `RequesterTag`, `Prepare`, `Add`, `Watching`, `Monitor`, `HasFiles`, `Missing`, `Page`, `RemoveRequestedMedia` | requests of the `MediaType` in its `Definition` |

`Definition` holds what differs in the shared parts: name, oldest supported version, API path, the media type it takes requests for, the parameters of the queue and Wanted lists, and `ReadWanted`, which turns one Wanted entry into an `arrapp.Title`. A title carries its own searches: `Alone` for just that title and `Together` for its season or artist. The core picks one from the settings and never builds a command itself. The key of a search is stored with its cooldown, so it must not change.

## Rules every module follows

- **Send every request through `arrapp.Client`** (`Get`, `List`, `Send`, `SendRemoval`). It refuses redirects so the API key never reaches another host, bounds response sizes and keeps the app's text out of errors.
- **Removal preserves files.** Check the library ID and external ID against a fresh record. Block removal if any requested movie, season or album has files or lacks file information. Return `arrapp.ErrRemovalUncertain` if a write may have reached the app and its outcome is unknown.
- **Never touch the database** and never keep state between calls.
- **A failed or incomplete read is an error**, never an empty result.
- **Adding is never repeated blindly.** The core records a step before `Add` and `Monitor`, and calls `Find` again when a reply is lost, so `Monitor` must be harmless to repeat. An `Add` that stopped before anything was sent returns `arrapp.ErrNotSent`, so the request can simply be tried again.
- **Every search names its titles** in `Items`, so a title that is already downloading isn't searched for again.
- **Keep the API key out** of errors, logs and returned data.

## Adding an app

1. Create `server/arrapps/<id>/` with `var Definition`, `type App struct{ *arrapp.Client }`, `func New(cfg arrapp.Config) (*App, error)` and the methods from the table. `radarr/` is the simplest example that takes requests.
2. Add one entry to `arrModules` in `server/arr_registry.go`.
3. Add a migration that lets the `arr_apps` table hold the new kind. An app that takes requests for a new media type also needs that type allowed in `request_titles`, and a way to know a title apart in `titleRef` (`server/request_titles.go`).
4. Settings that only this app has are checked in `server/arr_apps.go` and `server/keep_searching.go`. Whether it can search a season or artist at once is decided by `together` in `server/keep_searching_passes.go`.
5. Frontend: add it to `ARR_KINDS` and the table below it in `frontend/src/lib/arrApps.ts`.
6. Tests: write fixture tests against a local `httptest` server. Never point tests at a real app.

`TestArrModuleConformance` and `TestRegisteredArrModulesAreWiredEverywhere` then check the new module automatically.
