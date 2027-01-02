# Diet Coke Tracker

A self-hosted, single-user PWA for logging every Diet Coke of the year from a phone,
ending in a Wrapped-style review. The plan lives in [brief.md](brief.md).

**Status: Milestone 2 (fast logging).**

- **Logging:** one-tap preset tiles (long-press to adjust first), plus a "Something else…" form with
  any past date and time or "time unknown", and +1 refill.
- **Changes:** tap any entry to edit it, swipe left or use the editor's button to delete it, and
  undo either.
- **Settings:** presets, vessels, varieties, locations and occasions.
- **Data:** CSV import with a preview, CSV/JSON export, and an offline outbox.
- **Operations:** nightly backups and Cloudflare Access token validation.

- **Backend:** Go standard library HTTP with CGO-free SQLite (`modernc.org/sqlite`), WAL mode.
  One static binary with the web app and time-zone data built in.
- **Frontend:** Svelte 5, TypeScript and Vite, with a hand-written service worker and an IndexedDB outbox.
- **Runtime:** one container, one `/data` folder.

## Layout

```
cmd/dcw/            main: serve | healthcheck | backup PATH | version
internal/config     environment variables
internal/store      SQLite, migrations (internal/store/migrations), entries, options
internal/server     HTTP routes, same-origin checks, static files and cache headers
internal/access     Cloudflare Access JWT validation (RS256, key rotation)
internal/backup     nightly snapshots + retention
web/                Svelte app; `npm run build` writes web/dist, which Go embeds
web/src/sw-template.js   service worker (precache list injected at build)
web/src/lib/sync.ts      outbox: write locally first, send in order, never drop
```

## Development

Requires Go (see `go.mod`) and Node 22.

```sh
cd web && npm ci && npm run build && cd ..     # build the app once so Go can embed it
DCW_DATA_DIR=./data DCW_PORT=8080 go run ./cmd/dcw serve
# UI with hot reload (proxies /api to :8080):
cd web && npm run dev
```

Tests:

```sh
go test ./...                    # store, API, Access tokens, backups
cd web && npm run check          # svelte-check / TypeScript
cd web && npm test               # outbox and time unit tests
cd web && npm run e2e            # phone-size browser tests against the real server
```

CI runs all of these on every push. Pushes to `main` publish
`ghcr.io/danwillman/diet-coke-wrapped:main` and `:sha-xxxxxxx`. A `vX.Y.Z` tag publishes `:vX.Y.Z`.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `DCW_PORT` | `8080` | Listen port |
| `DCW_DATA_DIR` | `/data` | Database and backups |
| `DCW_TIMEZONE` | `America/Chicago` | Fallback zone, and the zone for the 03:00 nightly backup |
| `DCW_TRACKING_START` | `2027-01-01` | First tracked day (no "dry spell" before it) |
| `DCW_ACCESS_TEAM_DOMAIN` | empty | `yourteam` or `yourteam.cloudflareaccess.com` |
| `DCW_ACCESS_AUD` | empty | The Access application's AUD tag |
| `DCW_BACKUP_DAILY` | `14` | Daily snapshots kept |
| `DCW_BACKUP_MONTHLY` | `12` | Monthly snapshots kept |

With both Access variables set, every request except `/healthz` needs a valid
`Cf-Access-Jwt-Assertion`. The app checks its signature, issuer, audience and expiry, and
refreshes Cloudflare's keys hourly and whenever it sees an unknown key id. Leave both unset
only for local development; the server logs a warning when validation is off.

No secrets are needed.

## Deployment (home server)

1. Copy `compose.example.yaml` to the server as `compose.yaml`. Set the image tag, time zone,
   team domain and AUD, and change the `proxy` network name to your reverse proxy's network.
2. Create the data folder on **local disk** (not NFS/SMB) and make it writable by the
   container user: `mkdir data && sudo chown 65532:65532 data`.
3. The package is on GHCR. If it is private, run `docker login ghcr.io` on the server with a
   token that has `read:packages`.
4. `docker compose up -d`, then point the reverse proxy at `dietcoke:8080`.
5. Add `data/backups` to the homelab's normal off-machine backups.

### Cloudflare Access setup

1. Zero Trust → Access → Applications → Add → **Self-hosted**, for the app's subdomain.
2. Policy: **Allow**, Include → **Emails** → your exact email address only. Do not use
   "anyone with GitHub".
3. Login methods: **GitHub** only.
4. Session duration: **1 month** (the default 24 hours would mean a daily sign-in).
5. Copy the application's **AUD tag** into `DCW_ACCESS_AUD`.
6. Check: a private browser window gets the Cloudflare login for both `/` and
   `/api/bootstrap`.
7. If installing the app or loading icons fails on the phone, add a public-path override
   (Bypass) for `/manifest.webmanifest` and `/icons/*` only. They contain no private data.

## Importing

In the app, go to Settings → Data → Import, then paste the text or choose a file. You see a
preview first. The first line names the columns, in any order:

```
date,time,vessel,variety,location,place,note
2027-01-01,12:30,12 oz can,Regular,Home,,first of the year
2027-01-02,,20 oz bottle,Cherry,Car,,
```

- **Required columns:** `date`, `vessel`, `variety`.
- **Optional columns:** `time`, `location` (blank means Other), `place`, `note`, `size`,
  `occasion`, `rating` (1–5), `cost`, `refill` (yes/no) and `timezone`.
- **Dates and times:** dates can be `2027-01-31` or `1/31/2027`; times can be `14:30` or
  `2:30 pm`.
- **Blank time:** the drink is saved as "time unknown" and left out of hourly stats.
- **Matching names:** an exact name works, and so does any unique part of one (`cherry`,
  `fountain`).
- **Re-importing is safe:** each line gets a stable id, so the same lines never import twice.
  An export can be imported again the same way.

## Backups and restore

Each night after 03:00 (in `DCW_TIMEZONE`) the server writes a consistent snapshot with
`VACUUM INTO` and checks it with `PRAGMA integrity_check`. Snapshots go to
`/data/backups/daily-YYYY-MM-DD.sqlite`, and the first of each month is also kept as
`monthly-YYYY-MM.sqlite`. The server also writes a `pre-migrate-*` snapshot before any schema
migration; those are never pruned.

For an on-demand snapshot: `docker exec dietcoke /dcw backup /data/backups/manual-$(date +%F).sqlite`.

**Restore:**

```sh
docker compose stop dietcoke
mv data/dcw.sqlite data/dcw.sqlite.broken           # keep the old one until you're sure
rm -f data/dcw.sqlite-wal data/dcw.sqlite-shm       # stale WAL files must not be replayed
cp data/backups/daily-2027-03-14.sqlite data/dcw.sqlite
sudo chown 65532:65532 data/dcw.sqlite
docker compose start dietcoke
curl -s https://<subdomain>/healthz   # through Access, or: docker exec dietcoke /dcw healthcheck
```

Entries logged on the phone after the snapshot are safe if they are still in the phone's
outbox. Entries the server had already confirmed after the snapshot time are lost, so
restore the newest good snapshot.

## Milestone 1 acceptance checks (on the real phone)

Automated tests already cover one-tap logging, undo, five offline entries syncing exactly
once, and the expired-session banner. These checks need the real phone and Cloudflare:

- [ ] Add to Home Screen from Safari: the silver-can icon and the name "Diet Coke" appear.
- [ ] Open the installed app: GitHub login (with two-factor) completes inside it and returns to it.
- [ ] Log a drink, then `docker compose restart`: the entry is still there.
- [ ] In Zero Trust, revoke the session (or wait for it to expire), log a drink, and see
      "Sign in to sync" and "1 waiting to sync". Tap the banner, sign in, and the entry syncs
      once.
- [ ] Airplane mode: the app opens and logs. Turning it off syncs the entries.

## Values to verify (from the brief)

The seed data is a starting point to check against current manufacturer and restaurant figures:

- Caffeine: every caffeinated variety is seeded at 46 mg per 12 fl oz (12.96 mg/100 ml);
  Caffeine Free is 0.
- Fountain sizes: S 16 oz, M 21 oz, L 30 oz.
- Glass bottle: 8 oz.
- iOS support for Background Sync (the app does not rely on it either way).

Changing a value in settings later will not rewrite past entries; only entries whose variety
or volume changes are recalculated.
