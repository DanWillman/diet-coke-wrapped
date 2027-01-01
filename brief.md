Diet Coke Tracker: Implementation Plan
Written 2027-01-01. Status: plan only, no code exists yet.

0. For the implementing agent
This document is self-contained. Start in an empty repo.

Build the milestones in section 9 in order. Each ends deployable and has acceptance checks.
Section 10 lists the owner's open decisions, each with a default. Ask about them once, at the start, then use the defaults for anything unanswered.
Anything marked verify is an assumption to test, not a fact.
When choices conflict, logging speed wins, then data safety, then everything else.
1. Goal
A self-hosted, single-user PWA for logging every Diet Coke in 2027 from a phone, ending in a Spotify-Wrapped-style review of the year.

Success looks like

The usual drink is logged with one tap after opening the app, and any other drink in under 10 seconds.
Logging works with no signal and never loses or duplicates an entry.
The Wrapped is fun to swipe through and can be shared as images.
Running it means one container and one data folder.
Not building: multiple users, in-app login, social features, health advice, native apps, reminders to drink more.

2. Key decisions
Area	Decision	Why
Backend	Go, standard library HTTP, CGO-free SQLite driver	One static binary, tiny image, little to patch over a year
Frontend	Svelte + TypeScript + Vite, built to static files embedded in the binary	Small bundle, good animation support for Wrapped
Database	SQLite (WAL mode) in /data	One user; backup is a file copy
Offline	Service worker for the app shell, IndexedDB outbox for writes	Restaurants and cars have bad signal
Auth	Cloudflare Access with GitHub, in front of the app	Already decided by the owner
Stats	Calculated on the server from raw entries on request	A few thousand rows a year needs no caching or rollups
The stack is replaceable. The data model, interaction design and Cloudflare handling are the parts that matter.

3. Logging experience
Home screen
Top to bottom, designed for one thumb:

Today strip: today's count, year total, current streak.
Today's entries: tap to edit, swipe to delete, with a visible delete button in the editor too.
Preset tiles, in the lower half within thumb reach. Each is a complete drink, such as "Can · Regular · Home" or "Large fountain · Regular · McDonald's".
Something else button, which opens the full form.
One-tap flow
Tap a tile. The entry saves locally at once with the current time; the UI never waits for the network.
A confirmation shows for about 6 seconds with Undo and optional chips: rating, occasion, refill. Ignoring it is fine; the entry is already saved.
Guard against accidental double taps by ignoring a repeat of the same tile within about 1 second. A deliberate second drink must still work.
Long-press a tile to adjust it before logging. Offer the same action from a visible menu, for accessibility.

Full form
One sheet, no wizard. All choices are large chips, prefilled from the last entry:

Vessel, then size (only if that vessel has several)
Variety
Location, with an optional place name that autocompletes from history
Time: Now, 15 min ago, 1 hour ago, Pick. Any past date is allowed.
A collapsed "More" section: occasion, rating, cost, note
"Save as preset" toggle
Typing is never required.

Preset order
Pinned presets come first in the owner's order, so muscle memory works. The rest sort by recent use. Do not reshuffle tiles while the screen is open.

Repeat and refill
The latest entry has a +1 refill action. It copies the drink with the current time, sets the refill flag and sets cost to zero.

4. What to track
Field	Input effort	Wrapped use
Date and time	Automatic	Streaks, peak hour, busiest day, heatmap
Vessel and volume	Preset	Favorite vessel, total volume
Variety	Preset	Flavor split, rarest pick
Location type	Preset	Home vs. out, favorite spot
Place name	Preset or autocomplete	Top restaurants
Cost	Preset default	Total spent, most expensive drink
Caffeine	Calculated	Total caffeine
Refill	One tap	Refill count
Occasion	Optional tap	"Your drink had a job" card
Rating 1–5	Optional tap	Best of the year, best source
Note	Optional typing	Quotes on the best-of card
Starting options (all editable and archivable in settings):

Vessels: 12 oz can, 7.5 oz mini can, 16 oz tall can, 16.9 oz bottle, 20 oz bottle, glass bottle, fountain (S/M/L), glass poured from a 2 L
Varieties: Regular, Caffeine Free, Cherry, Lime, Vanilla, Other
Locations: Home, Work, Restaurant, Fast food, Car, Friend's place, Movie theater, Travel, Other
Occasions: Morning start, With a meal, Afternoon slump, Treat, Social, Road trip
Caffeine values and fountain sizes are seed data. Verify them against current manufacturer figures; do not trust model memory.

Deferred on purpose: GPS (permission prompt and sensitive data for little gain), photos (slow input, larger backups), and barcode scanning (slower than a tile).

5. Data model
entries

id: UUID generated on the phone, which makes retries safe
consumed_at: UTC instant
timezone: IANA name from the phone
local_date, local_minute: calculated on the server at write time; all stats use these so travel does not shift history
vessel_id, variety_id, location_id, optional preset_id
place, occasion, rating, note: optional
volume_ml, caffeine_mg, cost_cents: copied onto the entry, so editing a default never rewrites history
is_refill, created_at, updated_at, deleted_at (soft delete)
vessels: name, icon, size options (label and ml), default size, sort order, archived varieties: name, color, caffeine per 100 ml, sort order, archived locations: name, icon, sort order, archived presets: name, vessel, variety, location, place, volume, cost, pinned, sort order, archived schema_migrations: applied versions; migrations run at startup, after an automatic backup

Rules

Options in use are archived, never deleted.
Changing an entry's variety or volume recalculates its caffeine. Other edits do not.
Store metric, display in the owner's preferred unit.
A day runs midnight to midnight local time.
Unknown cost is stored as empty, not zero. Spending cards say how many entries had a cost.
6. API
Endpoint	Purpose
GET /api/bootstrap	Options, presets, recent entries and headline counts in one request
PUT /api/entries/{id}	Create or replace; repeating it has no extra effect
DELETE /api/entries/{id}	Soft delete; also repeatable
GET /api/entries?from=&to=	History
CRUD under /api/presets, /api/vessels, /api/varieties, /api/locations	Settings
GET /api/stats?year=	Ongoing dashboard
GET /api/wrapped/{year}	Ordered Wrapped cards with their data
GET /api/export?format=csv|json	Full export
POST /api/import	CSV import with a dry-run preview
GET /healthz	Container health; no private data
Validate all input on the server. Reject cross-origin writes.

7. Offline, PWA and Cloudflare Access
This is the riskiest part. Prove it on the real phone in Milestone 1.

Sync
Every write goes to the IndexedDB outbox first, then the UI updates, then it sends in order.
Flush on app open, on return to foreground, on reconnect and after each write. Do not depend on Background Sync, as iOS support is lacking (verify).
Remove an item only after the server confirms it. Keep it on network errors, 401s and 5xx. Surface permanent validation failures for correction; never silently drop them or let one block the queue.
Show a small "3 waiting to sync" indicator only when something is waiting.
Last write wins. That is enough for one user.
Expired sessions
Cloudflare's docs say AJAX requests carrying X-Requested-With: XMLHttpRequest get a 401 when the session has expired. Send it on every API call.
Also treat a redirect or an HTML response to an API call as an expired session, as a fallback.
When expired, logging keeps working offline. Show a quiet "Sign in to sync" banner rather than interrupting.
The banner does a full-page navigation to a path such as /reauth, which the service worker must never serve from cache. Cloudflare then shows its login, and the server redirects back to /.
Set the Access application session to one month, the documented maximum. The default is 24 hours, which would be irritating here.
Manifest and icons
Link the manifest with crossorigin="use-credentials"; otherwise it may be fetched without the Access cookie.
If install or icons still fail, make only the manifest and icon paths public in Access. Cloudflare documents a "public path override" for this. They contain no private data.
Service worker
Precache the versioned app shell. Never cache /api/* responses in it, and never store a Cloudflare login page as the app shell.
Serve index.html and the service worker file with Cache-Control: no-cache; give hashed assets a long cache life.
Apply updates on the next launch, never in the middle of an entry.
Phone checks
On iOS, verify that GitHub login completes inside the installed app and returns to it, including two-factor login.
Respect safe areas, use inputs of at least 16 px text to avoid iOS zoom, and use tap targets of at least 48 px.
Origin protection
Cloudflare Access only protects traffic that passes through it. If the reverse proxy is reachable on the LAN, the app is open there.

Support optional validation of the Cf-Access-Jwt-Assertion header, enabled by setting the team domain and AUD tag.
Check signature, issuer, audience and expiry. Fetch keys from https://<team>.cloudflareaccess.com/cdn-cgi/access/certs and refresh them, since they rotate.
When enabled, reject every request without a valid token, except /healthz.
Recommended on, unless the owner wants direct LAN access.
8. Wrapped
A full-screen story: tap or swipe to advance, progress bar on top, one idea per card, bold type, animated numbers. Respect reduced-motion settings.

Cards
Opening: "Your 2027 in Diet Coke"
Total drinks, with average per day
Total volume, with a playful comparison
First of the year: when, where and what
Favorite vessel
Flavor split, plus rarest pick
Your places: home vs. out, top named places
Peak hour: weekday-by-hour heatmap
Biggest day and busiest month
Longest streak, and longest dry spell
Caffeine total
Money: spent, and refills claimed
Occasions
Best of the year: highest rated, with its note
Your persona
Summary: a single shareable poster
Rules
A card needs enough data to be honest, or it is skipped. For example, no "best of" card with fewer than 5 ratings. Keep thresholds in one place.
No invented comparisons to other people, such as "top 1% of drinkers". There is no such data.
Define tie-breaks so results do not change between views.
Averages and dry spells use only elapsed days. Set a tracking start date so time before tracking began is not called a dry spell.
Keep the tone playful, with no health judgment.
Personas
Score each from the data, pick the strongest, and show the reason. Examples: The Can Purist, Fountain Connoisseur, The 3 PM Regular, Night Owl, Flavor Explorer, Creature of Habit, Refill Champion, Weekend Warrior.

Timing
Available all year as "2027 so far", so problems show up before December.
Becomes the final edition on 2028-01-01. Nothing is frozen: late corrections still count.
The year is a parameter, so 2028 works without changes.
Sharing
Every card exports as a 1080×1920 PNG through the phone's share sheet, with download as the fallback.
Design cards at that fixed size and use one source for both screen and export.
Prepare the image before the share button is tapped, because browsers require sharing to follow a tap directly.
Offer a "hide places and cost" switch for shared images.
Use an original silver, red and black look. Do not bundle Coca-Cola logos or fonts.
9. Milestones
The year has already started, so logging ships first. Wrapped is not needed until December.

M1: Deployed skeleton
Container, database, health check, minimal installable PWA that saves one hardcoded entry, real subdomain, Cloudflare Access.

Installs on the owner's phone with the right icon
GitHub login works inside the installed app
An entry survives a container restart
Clearing the session shows the sign-in banner, and signing in recovers without losing a queued entry
M2: Fast logging (start using it daily)
Presets, full form, edit, delete, undo, backdating, offline outbox, settings, CSV import and export, automatic backups.

The usual drink takes one tap from the home screen
Five entries made in airplane mode sync exactly once
January's interim entries are imported with correct dates
A backup has been restored successfully into a fresh container
M3: History and stats
Calendar, filterable history, simple charts, streaks.

Totals match a hand-checked fixture
Tests cover daylight-saving changes, travel across time zones, late-night entries and leap years
M4: Wrapped
Cards, personas, animation, image sharing. Aim for October 2027 to leave time to polish.

A generated full-year dataset renders every card
Empty, single-entry and sparse years render sensibly
Sharing works from the installed app on the owner's phone
M5: Optional extras
Monthly mini-recap, home-screen shortcuts (Android), iOS Shortcut or NFC tag on the fridge. Anything that calls the API from outside the app needs its own Access service token.

Testing approach
Unit tests for stats, personas and time handling, using an injectable clock
API tests against a temporary SQLite file, including repeated and out-of-order requests
A few browser tests at phone size: one-tap log, undo, offline then sync, expired session
A developer command that generates a realistic fake year, which must refuse to run on a non-empty database
10. Owner decisions
Question	Default
iPhone or Android?	Support both, test iPhone first
Subdomain?	Set at deployment
Where are images built?	GitHub Actions to a private GHCR package
Server CPU type?	amd64
Is direct LAN access wanted?	No; validate the Access token
Track cost?	Yes, optional, from presets
Do Coke Zero or Diet Pepsi count?	No. Could be added later as "stand-ins", counted separately
Units and currency?	US fluid ounces and USD
11. Deployment and operations
Image: multi-stage build, minimal non-root final image, one port (8080), no outbound network needed except Cloudflare's keys when token validation is on.

Configuration: environment variables for port, data path, default time zone, Access team domain, Access AUD tag and backup retention. No secrets are required.

Compose file should include: pinned image tag, /data volume, restart policy, health check, read-only root filesystem, and attachment to the existing proxy network with no host port published by default.

Watch for

The data folder must be writable by the container's non-root user.
Keep the live SQLite file on local disk, not NFS or SMB.
A minimal image has no shell or curl, so the binary needs its own health-check command.
Bundle time-zone data in the binary.
Backups: a nightly consistent SQLite snapshot (not a raw copy of a live file) to /data/backups, keeping 14 daily and 12 monthly. Include /data/backups in the homelab's normal off-machine backups. The README must document the restore steps.

Cloudflare setup

Create a self-hosted Access application for the subdomain.
Allow only the owner's exact email, with GitHub as the only login method. Do not allow "anyone with GitHub".
Set the session duration to one month.
Copy the AUD tag into the container configuration.
Confirm a private browser window gets the login page for both / and /api/bootstrap.
12. Until M2 ships
Keep a phone note, one line per drink, that the importer will accept:

date,time,vessel,variety,location,place,note
2027-01-01,12:30,12 oz can,Regular,Home,,first of the year
Only date, vessel and variety are essential. If time is blank, the importer marks it unknown and leaves that entry out of hourly stats. This needs a time_known flag on entries, true by default.

13. References
Checked 2027-01-01:

Access session durations and the 401 header
Access path rules and public overrides
Validating Access tokens
Manifest credentials, MDN