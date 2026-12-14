# Protocol

Every request the companion makes, all to one site (by default `https://gold-forever.app`), but the
addon's releases on GitHub, which it asks only when you turn on keeping the addon up to date.

The site moved there from `gold-forever.evensberget.com` on 2026-10-22; the old name answers 308 to the
same path on the new one. A redirect normally loses the `Authorization` header when it changes domain,
so the companion carries the token across a redirect only to `https://gold-forever.app`, and to no other
host (`internal/server`, `carryToken`). Another client that follows the 308 should do the same, or use
the new address directly.
Anything here can be done with `curl`, so you can check the app against this list or write your own
client. A request not listed here is a bug. The server's own statement of these routes is the OpenAPI
spec in [`internal/server/openapi.yaml`](internal/server/openapi.yaml), which the app's request and
answer types are generated from; where this page and the spec differ, the spec is right.

## Your token

Make one at `/me/tokens`, or link the app (below). Send it as `Authorization: Bearer <token>`.
It's shown once, and the server keeps only its hash. Revoking it at `/me/tokens` stops every client
that uses it.

## Upload a save

```http
POST /api/v1/saves?name=GoldForever.lua
Authorization: Bearer gf_...
Content-Type: application/octet-stream
Content-Encoding: gzip
User-Agent: gold-forever-companion/<version> (<os>)

<the bytes of GoldForever.lua, exactly as the game wrote them, gzip>
```

```sh
curl -H "Authorization: Bearer $GF_TOKEN" -H 'Content-Type: application/octet-stream' \
  --data-binary @GoldForever.lua 'https://gold-forever.app/api/v1/saves?name=GoldForever.lua'
```

- **What the server reads:** the file itself. `name` only labels the upload in your list. Nothing
  about your disk is sent: no path, no WoW account folder name, no computer name.
- **Limits:** 10 MiB for a WoW: Forever save and 32 MiB for a retail one, told apart by the save's own
  `interface` number. Sending the same file twice is harmless, because the server recognises it by its
  content hash and answers `already imported`.
- **Compressed:** the companion sends the save gzip (`Content-Encoding: gzip`), about a tenth of its
  size, so a slow uplink finishes before a proxy's timeout. The limits are the inflated size. A server
  from before gzip uploads answers 415; the companion then sends the save again uncompressed.

| Answer | Body | What a client does |
|---|---|---|
| 200 | `{"status":"imported","problems":0,"saves":12}` | Done |
| 200 | `{"status":"already imported","saves":12}` | Done: the server had it |
| 200 | anything else (a proxy's or a captive portal's page) | Not the server's answer: tries again later |
| 400 | `{"status":"unknown game","reason":"unknown game version 30403"}` | Shows the reason; doesn't resend |
| 401 | `{"status":"unauthorized"}` | Stops; the token is wrong or revoked |
| 403 | `{"status":"…"}` (account suspended, or a token without upload rights) | Keeps the save; tries again in 30 minutes |
| 413 | `{"status":"too large","reason":"a forever save may be at most 10 MB"}` (no `reason` past the 32 MiB transport limit) | Shows it, with the reason; sends the same save again at the next start and once a day, until it goes through or a newer save replaces it |
| 408 | `{"status":"cut short","reason":"the body ended after … bytes; send it again"}` (a timeout on the way) | Tries again later, as for any other status |
| 415 | `{"status":"send the file as application/octet-stream"}` | A client bug; doesn't resend. To a gzip upload, a server from before gzip: sends it again uncompressed |
| 422 | `{"status":"rejected","reason":"…"}` (not readable as a save) | Waits for the next save |
| 429 | `Retry-After: <seconds>`, `{"status":"rate limited","reason":"too many uploads from this account; try again in 40 s"}` (the limit is per account, across all its tokens) | Waits that long, then tries again |
| 429 | `Retry-After: 10`–`30`, `{"status":"busy","reason":"too many uploads at once; try again shortly"}` (the import queue is full) | Waits that long, then tries again |
| 503 | `Retry-After: 600`, `{"status":"paused","reason":"<the operator's message>"}` (uploads are paused) | Shows the reason; waits at least that long, then tries again |
| other 5xx, or no answer | — | Tries again later, waiting longer each time (1 minute, doubling to 30), and at least `Retry-After` when sent |
| any other status (404, 408, …) | — | Not the server's answer about the save (a proxy mid-deploy, a wrong `url`): tries again later, waiting longer each time |

The game decides which game a save belongs to: WoW: Forever or retail, read from the save's own
`interface` number. A save from any other game is refused with 400.

## The latest version

```http
GET /api/v1/companion/latest
```

`{"version":"v0.1.0","url":"https://github.com/gold-forever/companion/releases/tag/v0.1.0"}`

Asked at start and then once a day, with no token, so it says nothing about who asks beyond the
`User-Agent`. A 404 means the server names no release. When the answer is newer, the settings page
shows a notice with the link. A `url` that is not under `https://github.com/gold-forever/companion/releases/`
or on the site is refused, with no notice.

On the **Stable** channel (the default) that is all it asks, and it offers the answer only when it is a
release: a version with a pre-release part (`v1.0.1-rc.1`) is no update there. On the **Snapshot**
channel (`"companionChannel": "snapshot"` in the settings file) it also asks GitHub, at the same times
and with no token:

```http
GET https://api.github.com/repos/gold-forever/companion/releases/tags/companion-snapshot
```

The release's title is `Snapshot <version>` (`v1.0.0-snapshot.202612051530.2ceabf9`: the last tag,
then when and from which commit main was built). It offers the newer of that snapshot and the site's
release, when either is newer than what runs; a snapshot ranks above the tag it was built after and
below the next release.

The companion downloads only two things, both from GitHub, and never with your token:

- **Its own update, only when you press Update** (on the page, the banner or the tray):
  `SHA256SUMS`, `SHA256SUMS.sig` and this system's file (the Mac's is
  `gold-forever-companion-macos-universal`) from
  `https://github.com/gold-forever/companion/releases/download/<tag>/`, where `<tag>` is the release's
  tag or `companion-snapshot`. It downloads the file only once `SHA256SUMS.sig` is an ed25519 signature,
  by the key built into the companion (`internal/platform/signing/signing-key.pem`), of its first line
  `gold-forever-companion <version>` followed by `SHA256SUMS`, for the version it offered; and it runs
  the file only when it matches its line in `SHA256SUMS`. A build with no key built in never installs
  an update; the page links the release instead. On Windows and Linux it runs the file, which installs
  itself over the running copy; on a Mac it replaces the `.app`'s binary and starts it with `--updated`,
  which stops the running copy and takes over its page.
- **The addon, only when you turned on "Keep the addon up to date"**: see
  [The addon's releases](#the-addons-releases-only-when-you-turn-it-on).

```sh
curl https://gold-forever.app/api/v1/companion/latest
```

## The addon's releases (only when you turn it on)

```http
GET https://api.github.com/repos/gold-forever/addon/releases?per_page=20
GET https://github.com/gold-forever/addon/releases/download/addon-v<version>/GoldForever-<version>.zip
GET https://api.github.com/repos/gold-forever/addon/releases/tags/addon-snapshot
GET https://github.com/gold-forever/addon/releases/download/addon-snapshot/GoldForever-<version>.zip
```

Off by default. The settings page's "Keep the addon up to date" asks you to confirm before it turns
on; from then the companion asks GitHub at start and every 6 hours, with no token and nothing about
you. What it takes depends on the page's channel (`"addonChannel"` in the settings file):

- **Release** (the default): the newest `addon-v<version>` release that is neither a draft nor a
  pre-release. It replaces an older release, and also a beta or a snapshot, so picking Release again
  returns you to a released build.
- **Beta**: the newest `addon-v<version>` release by version, pre-releases (`-alpha.N`, `-beta.N`,
  `-rc.N`) included. It replaces an older build, and a snapshot. A settings file from before the
  channels with `"addonPrereleases": true` reads as Beta.
- **Snapshot**: the rolling `addon-snapshot` pre-release built from the addon's main branch, whose zip
  is named for its version (`0.16.1-snapshot.202611031530.2ceabf9`). It replaces whatever installed
  build has another version, newer or not.

Beta and Snapshot builds are untested; the page says so. Where the `.toc` of an installed
`GoldForever` addon names a build the channel replaces, it downloads `GoldForever-<version>.zip` from
that release's page, and installs it only when it matches the SHA-256 GitHub publishes for the file
(the asset's `digest`). The zip may hold only `GoldForever` and `GoldForever_…` folders; `GoldForever_Data` is never replaced, and
SavedVariables are never touched. Turning it off stops any download under way.

```sh
curl -s 'https://api.github.com/repos/gold-forever/addon/releases?per_page=20' | jq '.[0].assets[] | {name, digest}'
```

## Which account the token uploads to

```http
GET /api/v1/companion/account
Authorization: Bearer gf_...
```

`{"publicName":null,"battleTag":"Goldsmith#1234"}`

Asked at start and after each link, so the settings page and the tray can say "Uploading to
Goldsmith#1234", or the public name once one is set. The answer stays in the app's memory: it is shown
only to you, in the app, and never logged or sent anywhere. A 404 (a server from before the route), a
401 or 403, or no connection shows no account and changes nothing else; a failed ask keeps the account
already shown, and while the server cannot be reached it is asked again later.

## Linking the app (a device code, as in RFC 8628)

`gold-forever-companion link` does this, and so does "Link this computer" on the settings page. No token is sent: linking is
how the app gets one.

1. **The app asks for a code:**

   ```http
   POST /api/v1/device/code
   Content-Type: application/json

   {"client":"gold-forever-companion","hostname":"<this computer's name>"}
   ```

   `{"device_code":"…","user_code":"BCDF-GHJK","verification_uri":"https://…/link","verification_uri_complete":"https://…/link?code=BCDF-GHJK","expires_in":600,"interval":5}`

   - The hostname only names the token you approve ("Companion on <hostname>"), so you can tell your
     devices apart at `/me/tokens`. The server keeps letters, digits, spaces and `-_.`, at most 50;
     a computer with no usable name is sent as "this computer".
   - The `device_code` is the app's secret for the next step and is never shown. The `user_code` is
     what you check on the site.
   - The app opens `verification_uri_complete` in your browser only when it is a page of the site it
     talks to (or of `https://gold-forever.app`); any other link is refused, never opened.
   - 503 means too many codes are waiting on the server: try again later.

2. **You approve it:** you open the link, sign in, check that the code matches the one the app
   shows, and approve or deny.

3. **The app waits for the token,** asking every `interval` seconds (5):

   ```http
   POST /api/v1/device/token
   Content-Type: application/json

   {"device_code":"…"}
   ```

   - 400 `{"error":"authorization_pending"}`: not decided yet; ask again.
   - 400 `{"error":"slow_down"}`: asked too soon. The app adds 5 seconds to its interval for good.
   - 400 `{"error":"access_denied"}`: you denied it. The app stops.
   - 400 `{"error":"expired_token"}`: the code is past its 10 minutes, unknown, or already used. The
     app stops; it also stops on its own once `expires_in` has passed.
   - 200 `{"access_token":"gf_…","token_type":"Bearer","scope":"saves:write prices:read"}`: the token,
     given once. The app saves it in its settings file (readable only by you) and never prints it.
   - A 5xx answer or no answer is waited out until the code expires.

## Prices into the game

At start, when the event stream (below) says a market's prices were rebuilt, every 5 minutes otherwise
(the fallback when the stream is down), and right after one of its own uploads answers `imported`, one request per
game a save was found for (Forever, interface 16000–16999: `game=forever`; retail, interface 110000
and up: `game=retail`) for the markets of your account's characters in that game:

```http
GET /api/v1/prices?game=forever
Authorization: Bearer gf_...
If-None-Match: "<the ETag of the prices in the game>"
```

`game` is `forever` (the server's default) or `retail`; an unknown one is 400. Without `market`, the
answer holds every market of your own characters in that game that has pooled prices (at most 8). A
market in the settings (`"market"`) or `run --market` asks for that one market instead in the game
its key starts with (`&market=forever-EU-normal-horde`), to try a market out; the server answers 404
when it prices no such market.

`If-None-Match` is sent only when every flavour of the game already has the `Data.lua` of that same
request; what was written and its one ETag are kept per game in `prices.json` in the app's data folder.
A failing game leaves the other's prices written.

- 200 `{"v":1,"game":"forever","at":<epoch s>,"markets":[{"market":"forever-EU-normal-horde","items":[{"id":2589,"value":1234,"minBuyout":1100,"players":1,"scannedAt":<epoch s>}, …]}, …]}`
  (for one market: `{"v":1,"game":"forever","market":"…","at":…,"items":[…]}`): prices in integer
  copper. The app checks every field (version 1, the game and market it asked for, plain integers,
  ids above 0, nothing negative or past 2^53, market keys of letters, digits, `-` and `_`, none twice);
  any fault refuses the whole answer and the last good file stays. No markets writes an empty table.
  An item may also carry `"week"`, the median of its daily pooled values over the 7 days before its
  `scannedAt`, in copper, absent when the server has too little history; one that is not an integer from 1 to 2^53−1 is read as absent for
  that item and refuses nothing.
  A thin price, one resting on so few units (5 or fewer) that one listing can move it, also carries
  `"units"`, the units on sale in its newest pooled scan; an older server sends none. One that is not
  an integer from 0 to 2^53−1 is read as absent for that item and refuses nothing.
  An item may also carry `"sold"`, the units gone per 7 days (absent under a day of scans, 0 when
  known and none went), and `"listed"`, the units in the market's latest scan (0 when absent from it);
  an older server sends neither. One that is not an integer from 0 to 2^53−1 is read as absent for that
  item and refuses nothing.
- An answer over 4 MB (retail: 8 MB), or one whose `Data.lua` would be over 2 MB (retail: 4 MB), is
  refused and the last good file stays; a market taking over 400 KB of it (retail: 1.25 MB) is written
  with a warning. Retail's markets are realm groups of 8–13k items.
- 304, no body: the prices are unchanged; nothing is written.
- 401 (a wrong or revoked token), 403 (a suspended account, or a token without `prices:read`), 404
  and 400 write nothing; the next try is at the next poll (5 minutes).
- 5xx or no answer writes nothing and is tried again after 1, 2, 4 … up to 30 minutes, as uploads
  are (a server still loading its prices after a start answers 503 with `Retry-After: 15`); 429 after
  `Retry-After`.

The app then writes `Interface/AddOns/GoldForever_Data/` in each flavour folder of the game: a TOC with
the interface number its save names, and `Data.lua`, one table of integers under quoted market keys
(`[itemId] = { value, minBuyout, players, scannedAt }`, with `week` fifth when the item has one and
`units = <n>` after the numbers when its price is thin, then `,sold=<n>` and `,listed=<n>` when the
server sent them; none of these changes `v`),
each through a temporary file renamed into place. WoW's Lua 5.1 refuses a function of over 262,143
constants, which a file near its limit holds: past 65,536 literals, the main chunk's table stops and the
rest of its market, candle and plan entries are assigned in functions of their own
(`do local function f(t) t[2589] = { … } end f(GoldForever_Prices.markets["…"]) end`), each under that
budget. The table loaded is the same, and `v` stays 1. The server never sends Lua, so a compromised server
could send wrong prices but could never run code in your game.

## The site's event stream (gf#405, gf#406)

`GET /api/v1/companion/events` with the token, answered `text/event-stream` (Server-Sent Events). The events are
signals only; the companion fetches the data over the calls in this document:
- `hello` on connect; `shared` when the account's lists or profiles changed (it fetches the shared state);
  `prices` with `{"market":"…"}` when a market it carries was rebuilt (it fetches that game's prices);
  `names` when the names-wanted list changed (it fetches it).
- Each event has a growing `id:`; on reconnect the companion sends `Last-Event-ID`. A `: keepalive` comment
  arrives every 25 seconds. A dropped stream is retried with a backoff; meanwhile the 5-minute poll carries on.
- Rewrites of `Data.lua` are debounced to at most one every few seconds.

## Shopping lists and sale profiles

With every price refresh, one request for the account's shopping lists and sale profiles, the same for
every game of the account:

```http
GET /api/v1/shared/state
Authorization: Bearer gf_...
If-None-Match: "<the ETag of the shared state held>"
```

- 200 `{"v":1,"at":<epoch s>,"lists":[{"id":"…","edited":<epoch s>,"string":"GFL1:…"}],"profiles":[{"id":"…","edited":<epoch s>,"string":"GFP1:…"}]}`:
  when the account's set last changed, and each list and profile with its id and last edit. The app
  checks it (version 1, plain integers, at most 50 lists and 50 profiles, ids of 1–64 `A-Z a-z 0-9 _ -`
  none twice in a kind, strings starting `GFL1:` or `GFP1:` of printable ASCII only); any fault keeps
  the last good state (or writes none), as does a failed request. Up to 1 MB; it is kept with its ETag
  in `prices.json`. 401 and 403 are as for prices.
- 304: the state held is still current.
- 404: historical, from servers before shared lists and profiles; still accepted as no state:
  `Data.lua` goes without one, and the addon keeps its own.

`Data.lua` carries it beside `at` as `shared = { at = <n>, lists = { { id = "…", edited = <n>,
string = "GFL1:…" } }, profiles = { { id = "…", edited = <n>, string = "GFP1:…" } } }`, counted in the
game's file limit; the addon merges it by id, the newer `edited` winning. A changed state rewrites
`Data.lua` even when the prices answer 304; after a restart, when the prices written are no longer in
memory, that one refresh asks for the prices without `If-None-Match`.

## Your characters

With every price refresh, one request for the characters of your account on every WoW account linked
to it, so the addon knows mail to any of them as mail to your own character. Your WoW accounts each have
their own saves, so without this the addon only knows the characters of the one it is running on.

```http
GET /api/v1/companion/characters
Authorization: Bearer gf_...
If-None-Match: "<the ETag of the list held>"
```

- 200 `{"characters":[{"game":"forever","realm":"Soulseeker","name":"Goldsmith"}, …]}`: each
  character's game, realm and name, nothing more. The app checks it (an array of at most 2000, each with
  a string `game`, `realm` and `name`); any fault keeps the last good list (or writes none), as does a
  failed request. A character of a game the app does not know, with an empty name, an empty realm outside
  Forever, a realm or name over 64 bytes or one with a control character, is left out and the rest kept;
  one listed twice is written once. A Forever realm is `""`, as `GetRealmName()` is in game, and is
  written as `realm = ""`. Up to 256 KB; it is kept with its ETag in `prices.json`. 401 and 403 are as
  for prices.
- 304: the list held is still current.
- 404: a server from before the list; no list: `Data.lua` goes without one, and the addon knows only the
  characters of its own saves.

`Data.lua` carries each game's own characters beside `at` as `characters = { { realm = "…", name =
"…" } }`, counted in the game's file limit; a realm or name outside ASCII is written as `\ddd` escapes
of its UTF-8 bytes. It is a new optional field, so `v` stays 1 and an addon that does not read it loads
the file as before. A changed list rewrites the `Data.lua` of a game whose characters changed, even when
the prices answer 304.

## Your characters' levelling plans

With every price refresh, one request for each of your characters' own levelling plans, so the addon's
Path tab shows every step to 300 on both routes (auction and vendor), worked out on the site from the
character's latest skill, known recipes and its market's prices (gf design 018, decisions 9–11).

```http
GET /api/v1/companion/plans
Authorization: Bearer gf_...
If-None-Match: "<the ETag of the plans held>"
```

- 200 `{"characters":[{"game":"forever","realm":"","name":"Goldsmith","market":"…","professions":[…]}, …]}`:
  per character and profession its skill, when the plans were worked out, and both routes' steps,
  ranks, recipes to buy and trainers; copper as whole numbers, items, recipes and NPCs by ID, no names.
  The app checks it (an array of at most 2000 characters, each with a string `game`, `realm`, `name`
  and `market`, every profession with both routes, numbers where numbers belong, `sold` one of `week`,
  `part`, `none`, a trainer's `x` and `y` within 0–100); any fault keeps the last good plans (or writes
  none). A character of a game the app does not know, with an empty name, or listed twice is left out
  and the rest kept. Up to 8 MB; it is kept with its ETag in `prices.json`. 401 and 403 are as for prices.
- 304: the plans held are still current; nothing is written.
- 503 `prices loading`: the server is starting; the plans held stay, and the refresh is tried again
  sooner, as after any failure the server may get over.
- 503 `not set up`: a server without a planner; the plans held stay, and the refresh keeps its pace.
- 404: a server from before the plans; `Data.lua` goes without them.

A failed request never erases the plans written. `Data.lua` carries each game's own characters' plans
beside `at`, keyed so the addon finds one by realm, name and skill line:

```lua
plans = {
  [""] = {                                   -- the realm; a Forever realm is ""
    ["Goldsmith"] = { market = "forever-EU-normal-horde", professions = {
      [171] = { skill=150,computedAt=1796811300,scannedAt=1796806800,
        auction = { to=300,cost=494112,back=588230,crafts=230,training=50000,
                    ranks={{rank="Artisan",at=225,cost=50000,level=35}},
                    recipesToBuy={{recipeId=6624,at=164,itemId=5642,price=1800,vendor=true}},
                    trainers={{npcId=3347,map=1454,x=55.6,y=36.8}},steps={
          {from=150,to=164,recipeId=7837,itemId=6371,crafts=23,buyCrafts=27,
           reagents={{itemId=3371,count=1},{itemId=6359,count=2}},cost=2341,back=3446,sold="none",
           learn=true,trainingCost=900},
        } },
        vendor = { … },
      },
    } },
  },
},
```

A route and a step keep the endpoint's field names; an optional number is left out when the server sent
none (`scannedAt`, `unpricedSteps`, a step's `itemId`, `cost`, `perWeek`, `trainingCost`, a rank's `cost`
and `level`, a trainer's `map`, `x`, `y`), a list when it sent none (`gaps`, `ranks`, `recipesToBuy`,
`trainers`, `buyTools`, `madeWith`), and a flag (`learn`, `tool`, `vendor`) unless true. A step's
`madeWith` is the reagents made with another profession,
`madeWith={{itemId=2840,count=356,recipeId=2657,skillLine=186,on="Alt"},{itemId=2841,count=120,recipeId=2659,skillLine=186,learn=true},...}`:
`count` whole units for the step's `buyCrafts`, made by that profession's (`skillLine`) recipe
`recipeId`, a spell ID, with `learn` when whoever makes it must first learn it from a trainer. `on`, a
string escaped as the others are, names the alt on the same realm that makes it; without `on` the
character makes it itself. `on` is left out when the server sent none, and an addon from before it
ignores it. `computedAt` and `scannedAt` are epoch seconds. It is a new optional field, so `v` stays 1. The plans are counted in the
game's file limit: about 9 KB a profession at 20 steps a route, 178 KB for 10 characters of two
professions; plans that would take the file over its limit are left out of it, with a warning, so they
never hold the prices back. Changed plans rewrite the `Data.lua` of their game even when the prices
answer 304.

## Your items' day candles

With every price refresh, one request for the last 14 days' day candles of the items your account cares
about, in each Forever market your characters play on, for the addon's auction house: the same open,
high, low and close, and units listed, that the site's item page draws (gf#444). There is no sold count:
the site's chart has none.

```http
GET /api/v1/companion/candles
Authorization: Bearer gf_...
If-None-Match: "<the ETag of the candles held>"
```

- 200 `{"days":14,"markets":[{"market":"forever-EU-normal-horde","from":1796256000,"items":[{"itemId":2589,"d":[[120,150,110,140,340],null,…]}, …]}, …]}`:
  per market the first day's start (00:00 UTC, epoch seconds) and its items, the most relevant first
  (held in bags and bank, then on shopping lists, then the recipes you know), at most 600 or about
  150 KB of JSON a market. Each item has one entry a day from `from`, oldest first: `null` for a day
  without a candle, else `[open, high, low, close, listed]`, copper then units. The app checks it (`days`
  1–31, market keys, `from` a day's start, every item with an ID and exactly `days` entries of `null`
  or five whole numbers 0–2^53−1, no market or item listed twice); any fault keeps the last good candles
  (or writes none). Up to 4 MB; it is kept with its ETag in `prices.json`. 401 and 403 are as for prices.
- 304: the candles held are still current; nothing is written.
- 503 `prices loading`: the server is starting; the candles held stay, and the refresh is tried again
  sooner.
- 404: a server from before the candles; `Data.lua` goes without them.

A failed request never erases the candles written, nor holds back the rest of `Data.lua`. It carries each
game's own markets' candles beside `at`, keyed by market and item ID; a day without a candle is `false`,
so `#d` is always the number of days:

```lua
candles = {
  ["forever-EU-normal-horde"] = {
    [2589] = { from=1796256000,d={{120,150,110,140,340},false,false,…,{155,155,140,150,310}} },
  },
},
```

It is a new optional field, so `v` stays 1. The candles are counted in the game's file limit: about
165–190 KB a market at the server's 150 KB of JSON. When they would take the file over its limit, the
least relevant items are left out, the last item of the market holding the most first, until it fits,
with a warning; the prices and the plans stay whole. Changed candles rewrite the `Data.lua` of their game
even when the prices answer 304.
