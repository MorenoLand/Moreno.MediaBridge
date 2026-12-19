This is a Jellyfin-authenticated dashboard for managing Transmission downloads, library automation, and requests, served as one Go binary with embedded web assets.

Sign in with your **Jellyfin** account, manage what is downloading, and pull movies
or whole seasons from remote Jellyfin servers into staging for Radarr/Sonarr —
or sort them straight into your library with no arrs at all.

It is one Go binary with the web assets embedded. No database, no build step
for the frontend, no third-party Go modules.

- Authenticates against Jellyfin's own endpoint — **no passwords are stored**
- Pause/resume and queue reorder for admins; viewing for every signed-in user
- Polls on an interval you choose and sorts active transfers to the top
- Poster art from TMDB, with a manual Identify search per download
- Finished downloads can be imported one at a time or in bulk
- Sync movies and shows from multiple remote Jellyfin servers into staging
- **Findrr**: search Torrentio from the dashboard, see posters/sizes/seeders,
  and add releases without leaving the page
- **Local sorting** with or without Radarr/Sonarr: point MediaBridge at your
  Movies and TV roots and it renames and moves everything itself
- Season/episode badges on cards, and an optional **combine series** view that
  folds same-series episodes into a single card
- Useful as an iframe inside a Jellyfin dashboard page, or standalone

## Requirements

- A Jellyfin server to authenticate against
- A Transmission daemon reachable over RPC
- Optional: Radarr/Sonarr for arr-based imports, Prowlarr/Seerr/FlareSolverr if
  you already run them — everything works without them

## Quick start

```bash
git clone https://github.com/MorenoLand/Moreno.MediaBridge.git
cd Moreno.MediaBridge

cp config.example.json config.json   # then edit the two URLs
go run .
```

Open <http://127.0.0.1:8788> and sign in with your Jellyfin username and
password.

### Production build

```bash
go build -o mediabridge.exe .
./mediabridge.exe -config config.json
```

Run it behind a reverse proxy for HTTPS. Set `secureCookie` to `true` in that
case.

### One-folder service layout

All companion services can live under a single folder, for example:

```
G:\Software\MediaStack\
    MediaBridge\mediabridge.exe -config config.json
    Sonarr\
    Radarr\
    Prowlarr\
    Jellyfin\
```

Each service only needs its own port; MediaBridge talks to them over
`127.0.0.1`.

## Configuration

Everything lives in `config.json` next to the binary. Copy
`config.example.json` and edit:

| Key | Default | What it does |
|---|---|---|
| `listen` | `127.0.0.1:8788` | Use `0.0.0.0:8788` to accept remote connections. |
| `jellyfin.url` | `http://127.0.0.1:8096` | Base URL of the Jellyfin server. |
| `jellyfin.clientName` | `MediaBridge` | Shown in Jellyfin's dashboard. |
| `jellyfin.deviceName` | `Server` | Shown in Jellyfin's dashboard. |
| `jellyfin.deviceId` | `moreno-mediabridge` | **Keep stable** across restarts, or Jellyfin logs a new device every time. |
| `jellyfin.apiKey` | *(none)* | Optional Jellyfin API key used for local library lookups when the session has no Jellyfin token. |
| `transmission.url` | `http://127.0.0.1:9091` | RPC is appended automatically. |
| `transmission.pollSeconds` | `3` | Front-end refresh interval. |
| `transmission.username` / `password` | *(none)* | Only needed when the daemon requires RPC auth. |
| `transmission.noauth` | `false` | Allows Transmission sign-in when the daemon has no auth. |
| `transmission.transauth` | `false` | Removes the login page: signs in against Transmission on load. Requires `transmission.username`. |
| `transmission.defaultAuth` | `jelly` | Which method the login page offers first: `jelly` or `trans`. |
| `transmission.seeding` | `false` | Uploads are blocked outright while downloading and torrents stop the moment they complete: MediaBridge sets the upload limit to 0 KB/s (Transmission treats that as no transfer at all), enforces a zero seed ratio, and re-checks every minute. Set `true` to allow normal seeding. |
| `radarr.host` / `port` / `apiKey` | *(none)* | Optional Radarr integration. Leave `apiKey` empty to disable. |
| `sonarr.host` / `port` / `apiKey` | *(none)* | Optional Sonarr integration. Leave `apiKey` empty to disable. |
| `sessionTTLMinutes` | `720` | Idle lifetime of a login. |
| `rememberMeDays` | `30` | "Remember me" session lifetime. |
| `secureCookie` | `false` | Set `true` behind HTTPS so the session cookie is `Secure`. |
| `controlsRequireAdmin` | `true` | Pause/resume/reorder need a Jellyfin administrator. |
| `appTitle` | `Transfers` | Wordmark above the login card. |
| `loginBackground` | *(none)* | Backdrop behind login: URL, file, or folder (random image per load). |
| `backdropRotateMinutes` | `5` | Minutes between backdrop swaps. `0` disables. |
| `logFile` | `mediabridge.log` | Single log file. Relative paths sit next to `config.json`. |
| `logMaxMB` | `10` | Cap for that file; it is truncated past this size. `0` disables the cap. |
| `torrentio.enabled` | `false` | Serves a Torznab endpoint at `/torrentio/api` for Prowlarr, and enables the Findrr search. |
| `torrentio.apiKey` | *(none)* | Required when enabled; Prowlarr uses the same value. |
| `torrentio.baseUrl` | `https://torrentio.strem.fun` | Torrentio scraper base URL. |
| `library.movies` | *(none)* | Root folder for sorted movies when no Radarr is configured. |
| `library.tv` | *(none)* | Root folder for sorted series/seasons when no Sonarr is configured. |
| `library.mode` | `auto` | `auto`: arrs when configured, else local paths. `local`: always sort locally. `arr`: always ask the arrs. |
| `library.recentSortRoots` | `[]` | Server-side list of recent sort destinations; written automatically and shared across devices. |
| `rr.autoSearch` | `false` | Background search for native catalog titles. Imported Radarr/Sonarr catalog entries stay passive; requests and explicit Search clicks still work. |
| `rr.autoApprove` | `false` | When `false`, only administrator requests are approved automatically. |
| `rr.searchIntervalMinutes` | `30` | Minimum gap between searches for the same title. |
| `rr.maxGrabs` | `3` | Cap on automatic grabs per search pass. |
| `rr.profile` | `hd-1080p` | Default quality profile (`any`, `sd`, `hd-720p`, `hd-1080p`, `ultra-hd`). |
| `rr.maxResolution` | `0` | Hard resolution ceiling: `0`, `480`, `576`, `720`, `1080`, or `2160`. |
| `rr.movieMaxSizeGB` | `0` | Reject movie releases larger than this. `0` disables the cap. |
| `rr.tvMaxSizeGB` | `0` | Reject TV releases larger than this. `0` disables the cap. |
| `rr.minSeeders` | `1` | Reject releases with fewer seeders. |
| `rr.blockAdult` | `true` | Reject adult/XXX categories, studios, and title tags. |
| `rr.allowedLanguages` | `["en"]` | Allowed audio tags. Empty means any. Detects common tags and Cyrillic titles. |
| `rr.allowMultiAudio` | `false` | Allow releases tagged `MULTI`/`DUAL`. |
| `solver.enabled` | `false` | Retry challenged indexer requests through a FlareSolverr or Byparr instance. |
| `solver.url` | `http://127.0.0.1:8191` | Solver `/v1` endpoint. |
| `solver.timeoutSeconds` | `60` | Maximum time for one bypass attempt. |
| `webhook.enabled` | `false` | POST request lifecycle events to one endpoint. |
| `webhook.url` | *(none)* | Webhook receiver URL. |
| `webhook.events` | `[]` | `pending`, `approved`, `available`, `declined`, `failed`; empty means all. |
| `cache.thumbnailMaxMB` | `512` | On-disk cap for cached remote Jellyfin thumbnails. `0` disables. |

Environment variables override the file: `MEDIABRIDGE_LISTEN`,
`MEDIABRIDGE_JELLYFIN_URL`, `MEDIABRIDGE_JELLYFIN_DEVICE_ID`,
`MEDIABRIDGE_TRANSMISSION_URL`, `MEDIABRIDGE_TMDB_API_KEY`,
`MEDIABRIDGE_POLL_SECONDS`, `MEDIABRIDGE_SESSION_TTL_MINUTES`,
`MEDIABRIDGE_SECURE_COOKIE`, `MEDIABRIDGE_CONTROLS_REQUIRE_ADMIN`,
`MEDIABRIDGE_REMEMBER_ME_DAYS`, `MEDIABRIDGE_APP_TITLE`,
`MEDIABRIDGE_LOGIN_BACKGROUND`, `MEDIABRIDGE_BACKDROP_ROTATE_MINUTES`,
`MEDIABRIDGE_RADARR_API_KEY`, `MEDIABRIDGE_RADARR_PORT`,
`MEDIABRIDGE_RADARR_HOST`, `MEDIABRIDGE_SONARR_API_KEY`,
`MEDIABRIDGE_SONARR_PORT`, `MEDIABRIDGE_SONARR_HOST`,
`MEDIABRIDGE_TRANSMISSION_USERNAME`, `MEDIABRIDGE_TRANSMISSION_PASSWORD`,
`MEDIABRIDGE_DEFAULT_AUTH`, `MEDIABRIDGE_TRANSMISSION_NOAUTH`,
`MEDIABRIDGE_TRANSAUTH`, `MEDIABRIDGE_SEEDING`.

## Using it without Radarr/Sonarr

1. Set `library.movies` to your movie root and `library.tv` to your TV root:
   ```json
   "library": { "movies": "D:\\Media\\Movies", "tv": "D:\\Media\\TV" }
   ```
2. Set `library.mode` to `"local"` (or leave `"auto"` with no arr keys).
3. Finished downloads get a **Sort into library** action that renames and moves
   them into those roots. Movies become `Title (Year)/Title (Year).ext`;
   episodes become `Series/Season XX/Series SxxEyy.ext`.
4. Radarr/Sonarr/Prowlarr/Seerr can stay configured or be removed entirely;
   nothing in MediaBridge requires them.

With arrs configured, sorting hands the folder to the arr as before, and the
arr decides names and destinations.

## Native library

The **Library** button opens the built-in replacement for Radarr, Sonarr, and
Seerr:

- **Library** searches TMDB, adds a movie or series to `catalog.json`, and shows
  what Jellyfin already has.
- **Wanted** lists monitored titles missing from Jellyfin and starts a search.
- **Requests** lets any signed-in Jellyfin user ask for a title; administrators
  approve or decline.
- **Downloads** shows native grabs and their import state.
- **Indexers** manages Torrentio, YTS, The Pirate Bay, Nyaa, and any Torznab
  endpoint.

A one-time import copies the existing Radarr/Sonarr catalogs without touching
either app:

```
mediabridge.exe -config config.json -import-arrs
```

Native grabs are added to Transmission, tracked by hash, and imported through
the same local sorter described above. `rr.autoSearch` controls the wanted-list
loop; `rr.autoApprove` controls whether non-administrator requests skip
approval. A missing Jellyfin API key only disables availability checks.

## Findrr

Findrr searches Torrentio from the dashboard. Type a movie or show (season
queries like `show s03` or `show S03E05` work), filter by resolution and type,
sort by seeders or size, and add releases straight to Transmission. Local
copies are badged `In library <size>` so you do not re-grab what you already
have. The same Torrentio results are also exposed as a Torznab endpoint at
`/torrentio/api` for Prowlarr.

## Remote Jellyfin sync

Sign in to another Jellyfin server from the **Remote** dialog, browse its
libraries, and download movies, seasons, or whole series into
`<Transmission download dir>/<Series>/Season XX/`. Local copies are badged the
same way, so you never pull something you already have. Finished batches sort
into your library with the same dialog.

## Embedding in Jellyfin

Serve MediaBridge on its own port and add an iframe to a Jellyfin dashboard
page:

```html
<iframe src="https://booty.example/web/#/"></iframe>
```

If the iframe is served from a different origin than MediaBridge, set
`Access-Control-Allow-Origin` on the proxy that fronts MediaBridge to allow
the origin of the page that renders it. Bind MediaBridge to loopback, or put
it behind a reverse proxy that only allows your own network through.

## Windows service

| Script | Purpose |
|---|---|
| `scripts/service/install-service.ps1` | Register MediaBridge as an NSSM Windows service. |
| `scripts/service/uninstall-service.ps1` | Stop and remove it. Keeps config and logs. |

## API

| Method | Path | Auth | Notes |
|---|---|---|---|
| `GET` | `/api/health` | no | Reachability of Jellyfin and Transmission. |
| `POST` | `/api/login` | no | `{username, password, remember?}`. Sets the session cookie (12h, or `rememberMeDays` when remembered). |
| `POST` | `/api/logout` | no | Clears the session. |
| `GET` | `/api/session` | no | Session state plus which login methods the server offers. |
| `GET` | `/api/torrents` | yes | The full dashboard payload: torrents, rates, remote batches, arr status. |
| `POST` | `/api/torrents/action` | admin | `{action, ids}`. Actions: `stop`, `start`, `force-start`, `pause`, `verify`, `reannounce`, `queue-top`, `queue-up`, `queue-down`, `queue-bottom`, `stop-seeding`, `remove`, `remove-data`, `move`, `rename`. |
| `GET` | `/api/torrent` | yes | Details for one torrent. |
| `POST` | `/api/torrent/add` | admin | Multipart: `file` or `url`, `paused`. |
| `GET/POST` | `/api/torrent/sort` / `/apply` | admin | Preview and apply library sorting. |
| `GET/POST` | `/api/artwork` / `/search` / `/select` | yes/admin | TMDB artwork and manual Identify. |
| `GET/POST` | `/api/remote/*` | admin | Remote Jellyfin accounts, browsing, downloads, and sorting. |
| `GET` | `/api/findrr` | admin | Torrentio search: `{q}`. Returns posters, sizes, seeders, magnets. || `GET` | `/torrentio/api` | API key | Torznab endpoint for Prowlarr (`torrentio.apiKey`). |
| `GET/POST` | `/api/session-settings` | yes/admin | Read or edit the Transmission daemon settings. |
| `GET` | `/api/rr/lookup` | yes | TMDB search for the native catalog: `{q, type?}`. |
| `GET/POST` | `/api/rr/catalog` | yes/admin | List the catalog with availability, or add a title. |
| `POST` | `/api/rr/catalog/monitor` / `/remove` | admin | Change monitoring or drop a title. |
| `GET` | `/api/rr/wanted` | yes | Monitored titles still missing from Jellyfin. |
| `GET` | `/api/rr/releases` | yes | Aggregated releases for a catalog title or free query. |
| `POST` | `/api/rr/grab` / `/search` | admin | Grab a listed release, or start a search pass. |
| `GET/POST` | `/api/rr/requests` | yes | Request queue; administrators see every request. |
| `POST` | `/api/rr/requests/status` | yes/admin | Approve, decline, or reset a request. |
| `GET` | `/api/rr/downloads` | yes | Native grabs and their import state. |
| `GET/POST` | `/api/rr/indexers` | yes/admin | Native search sources. |
| `POST` | `/api/rr/import-arrs` | admin | One-time import of the Radarr/Sonarr catalogs. |

## Privacy

- Your Jellyfin username and password are sent exactly once, to your Jellyfin
  server, and then thrown away. They are never
  logged, or held in memory after the response.
- Remote Jellyfin tokens are held in `remote.json` next to `config.json`,
  which is created with owner-only permissions. Passwords are never stored.

## Third-party code

`app/web/vendor/three.module.min.js` is three.js r160, vendored rather than
loaded from a CDN so the dashboard works offline. MIT licensed,
Copyright 2010-2023 Three.js Authors.

## License

MIT — see [LICENSE](LICENSE).
