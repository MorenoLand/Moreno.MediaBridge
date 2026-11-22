A Transmission dashboard with Jellyfin sign-in and remote Jellyfin sync. Sign
in with your **Jellyfin** account, manage what is downloading, and pull movies
or whole seasons from remote Jellyfin servers into staging for Radarr/Sonarr.

It is one Go binary with the web assets embedded. No database, no build step
for the frontend, no third-party Go modules.

- Authenticates against Jellyfin's own endpoint — **no passwords are stored**
- Pause/resume and queue reorder for admins; viewing for every signed-in user
- Polls on an interval you choose and sorts active transfers to the top
- Poster art from TMDB, with a manual Identify search per download
- Finished downloads can be imported one at a time or in bulk
- Sync movies and shows from multiple remote Jellyfin servers into staging
- Optional Torznab bridge to Torrentio so Prowlarr can search every provider it scrapes
- Useful as an iframe inside a Jellyfin dashboard page, or standalone

## Requirements

- Go 1.22 or newer to build (1.26 used in development)
- A Jellyfin server to authenticate against
- A Transmission daemon reachable over RPC

## Quick start

```bash
git clone https://github.com/MorenoLand/Moreno.MediaBridge.git
cd Moreno.MediaBridge

cp config.example.json config.json   # then edit the two URLs
go run .
```

Open <http://127.0.0.1:8788> and sign in with your Jellyfin username and
password.

Build a standalone binary instead:

```bash
go build -o mediabridge.exe .
```

The binary embeds `web/`, so it can be copied anywhere on its own.

## Configuration

`config.json` sits next to the binary (or in the working directory when using
`go run`). Every key has a working default, so a partial file is fine.

| Key | Default | Notes |
|---|---|---|
| `listen` | `127.0.0.1:8788` | Use `0.0.0.0:8788` to accept remote connections. |
| `jellyfin.url` | `http://127.0.0.1:8096` | Base URL of the Jellyfin server. |
| `jellyfin.clientName` | `MediaBridge` | Shown in Jellyfin's dashboard. |
| `jellyfin.deviceName` | `Server` | Shown in Jellyfin's dashboard. |
| `jellyfin.deviceId` | `moreno-mediabridge` | **Keep stable** across restarts, or Jellyfin logs a new device every time. |
| `jellyfin.apiKey` | *(none)* | Optional Jellyfin API key used for local library lookups when the session has no Jellyfin token. |
| `transmission.url` | `http://127.0.0.1:9091` | RPC is appended automatically. |
| `transmission.pollSeconds` | `3` | Front-end refresh interval. |
| `transmission.username` / `.password` | *(none)* | Credentials for the daemon's own RPC auth. Needed when the daemon has "Require authentication" enabled; polling fails without them. |
| `transmission.noauth` | `false` | Allows the Transmission sign-in option even when the daemon has **no** auth enabled. Off by default, because signing in with nothing to verify would be a false promise. |
| `transmission.transauth` | `false` | Removes the login page: the app signs in against Transmission on load and goes straight to the dashboard. Requires `transmission.username`. Only sensible when the daemon itself is protected, since it becomes the only thing between a browser and full control. |
| `transmission.defaultAuth` | `jelly` | Which method the login page offers first: `jelly` or `trans`. Ignored when Transmission sign-in is unavailable. |
| `radarr.host` / `.port` / `.apiKey` | `127.0.0.1` / `7878` / *(none)* | Optional. With a key, completed downloads Radarr never imported are badged and listed under the "Not imported" tab. Leave the key empty to disable. |
| `sonarr.host` / `.port` / `.apiKey` | `127.0.0.1` / `8989` / *(none)* | Same as `radarr`, for Sonarr (default port 8989). |
| `tmdb.apiKey` | *(Seerr default)* | Poster source for card view: a v4 Read Access Token (JWT, sent as Bearer) or legacy v3 key. Ships with Seerr's public default key so cards work with zero setup; replace with your own free key from [themoviedb.org](https://www.themoviedb.org/settings/api) to spare their rate limits. Empty disables posters (title cards instead). |
| `sessionTTLMinutes` | `720` | Idle lifetime of a login. |
| `rememberMeDays` | `30` | Lifetime when "Remember me" is checked. Only the session ID persists — never the password. |
| `secureCookie` | `false` | Set `true` when serving over HTTPS. |
| `controlsRequireAdmin` | `true` | Pause/resume/reorder need a Jellyfin administrator. Viewing stays open to every signed-in user. |
| `appTitle` | `Transfers` | Wordmark above the login card. |
| `loginBackground` | *(none)* | Backdrop behind the login screen: an `http(s)` URL, a local image file, or a directory — a directory serves a random `backdrop*`/`fanart*` image over 100KB per load, which suits a Jellyfin metadata tree. Served at `/login-bg`. |
| `backdropRotateMinutes` | `5` | Minutes between backdrop swaps (crossfaded, login and dashboard). `0` disables. Only directory pools rotate. |
| `logFile` | `mediabridge.log` | Single log file. Relative paths sit next to `config.json`. |
| `logMaxMB` | `10` | Cap for that file; it is truncated past this size. `0` disables the cap. |
| `torrentio.enabled` | `false` | Serves a Torznab endpoint at `/torrentio/api` so Prowlarr can search Torrentio’s providers. |
| `torrentio.apiKey` | *(none)* | Required when enabled; use the same value as Prowlarr’s API key for this indexer. |
| `torrentio.baseUrl` | `https://torrentio.strem.fun` | Torrentio scraper base URL. |

Environment variables override the file, which is handy for containers and for
keeping `config.json` identical across machines:

```
MEDIABRIDGE_LISTEN
MEDIABRIDGE_JELLYFIN_URL
MEDIABRIDGE_JELLYFIN_DEVICE_ID
MEDIABRIDGE_TRANSMISSION_URL
MEDIABRIDGE_POLL_SECONDS
MEDIABRIDGE_SESSION_TTL_MINUTES
MEDIABRIDGE_REMEMBER_ME_DAYS
MEDIABRIDGE_SECURE_COOKIE
MEDIABRIDGE_CONTROLS_REQUIRE_ADMIN
MEDIABRIDGE_APP_TITLE
MEDIABRIDGE_LOGIN_BACKGROUND
MEDIABRIDGE_BACKDROP_ROTATE_MINUTES
```

## HTTP endpoints

| Method | Path | Auth | Purpose |
|---|---|---|---|
| `GET` | `/` | no | The single-page app. |
| `POST` | `/api/login` | no | `{username, password, remember?}`. Sets the session cookie (12h, or `rememberMeDays` when remembered). |
| `POST` | `/api/logout` | no | Clears the session. |
| `GET` | `/api/session` | no | `{authenticated, username, isAdmin}`. |
| `GET` | `/api/torrents` | **yes** | The torrent list plus aggregate rates. |
| `POST` | `/api/torrents/action` | **yes, admin*** | `{action, ids, name?, location?}`. Actions: `pause`, `resume`, `force-start`, `verify`, `reannounce`, `move-up`, `move-down`, `move-top`, `move-bottom`, `stop-seeding` (no ids; enforces ratio 0 and stops seeders), `remove`, `remove-data`, `rename` (one id plus `name`), `move` (plus `location`). Returns the fresh list. |
| `GET` | `/api/torrent?id=` | **yes** | Full record for one torrent: trackers, peers, files, pieces. |
| `GET` | `/api/session-settings` | **yes** | Daemon configuration (paths and RPC id stripped). |
| `POST` | `/api/session-settings` | **admin only** | Allowlisted `session-set` keys. Unknown keys, wrong types and out-of-range values are rejected; script paths can never pass. |
| `POST` | `/api/port-test` | **admin only** | Whether the daemon's peer port is reachable. |
| `GET` | `/api/health` | no | Reachability of Jellyfin and Transmission. |

\* Admin only when `controlsRequireAdmin` is `true` (the default). Viewing
stays open to every signed-in user either way.

## Running as a Windows service

`scripts/service/install-service.ps1` registers it under NSSM:

```powershell
.\scripts\service\install-service.ps1 -NssmPath 'C:\path\to\nssm.exe'
```

It needs an elevated prompt. Pass `-ServiceName` and `-InstallDir` if your
defaults are not right.

| Script | Purpose |
|---|---|
| `scripts/build.ps1` | Build a release binary into `dist/`. `-CrossCompile` also emits Linux builds. |
| `scripts/service/install-service.ps1` | Register and start the Windows service. |
| `scripts/service/uninstall-service.ps1` | Stop and remove it. Keeps config and logs. |

## Layout

```
.
├── main.go                 thin entrypoint so `go run .` works
├── go.mod
├── config.example.json     template; copy to config.json
├── app/
│   ├── server.go           routes, handlers, lifecycle
│   ├── config.go           config.json + environment overrides
│   ├── jellyfin.go         Jellyfin authentication (incl. admin flag)
│   ├── transmission.go     Transmission RPC client (get + controls)
│   ├── session.go          in-memory sessions and the cookie
│   └── web/                embedded frontend assets
└── scripts/
    ├── build.ps1
    └── service/
```

`app/web` sits next to the package because `go:embed` can only reach files in
or below the package directory.

## Embedding in Jellyfin

Serve MediaBridge on its own port and add an iframe to a Jellyfin dashboard page:

```html
<iframe src="http://127.0.0.1:8788/" style="width:100%;height:70vh;border:0"></iframe>
```

If the iframe is served from a different origin than MediaBridge, set
`secureCookie: true` and put both behind the same reverse proxy, otherwise the
browser will not send the session cookie.

## Security notes

- Torrent controls (pause, resume, reorder, remove, verify, ...) need a
  signed-in session and, by default (`controlsRequireAdmin: true`), a Jellyfin
  administrator. Adding downloads, remote Jellyfin sync, sorting, Identify,
  and Findrr are admin-only. Viewing stays open to every signed-in user.
- Passwords go straight to Jellyfin over the request and are never persisted
  or logged. The Jellyfin access token is kept in memory for local library
  checks and is never written to disk. `jellyfin.apiKey` is an optional
  fallback for remembered sessions restored after a restart.
- The session cookie is `HttpOnly` and `SameSite=Lax`. Set `secureCookie` to
  `true` whenever the app is reached over HTTPS, including through a reverse
  proxy. The session ID is 32 random bytes.
- Remember-me sessions persist only hashed IDs. No raw session ID, password,
  or Jellyfin token is written to `sessions.json`.
- `/torrentio/api` is a Torznab endpoint protected by `torrentio.apiKey`. Use a
  long random value. It only searches Torrentio; it cannot control
  Transmission or read local files.
- **Transmission must have `rpc-authentication-required` set to `false`** for
  MediaBridge to connect. Bind MediaBridge to loopback, or put it behind a
  reverse proxy that requires authentication - do not expose port 9091
  directly.
- Dial Transmission over `127.0.0.1`. Transmission 4 rejects requests whose
  `Host` header is not on its host whitelist with a `421`, so going through a
  public hostname can fail even when the request is local.
- The server is built with Go 1.26.11 and has no third-party Go modules.
  `govulncheck` reports no known vulnerabilities in the code or standard
  library.
## Third-party code

`app/web/vendor/three.module.min.js` is three.js r160, vendored rather than
loaded from a CDN so the dashboard works offline. MIT licensed,
Copyright 2010-2023 Three.js Authors.

## License

MIT — see [LICENSE](LICENSE).
