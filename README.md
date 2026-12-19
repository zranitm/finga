# Finga

A browser-based 3D MMORPG-lite: pick a class, hunt mobs, level up, team up
in parties of up to 4, and loot. A Go server, Postgres, and a Babylon.js
client. The product design (what the game is) lives in `docs/`,
starting at `docs/README.md`.

This repository holds Stage 1, the proof of concept: the backend and the
client, with the proof-session checklist in `docs/proof-session.md`.

## Repository layout

```txt
server/   the Go module: the game (cmd/finga), its modules in layers
          (internal/application/, model/, repository/, handler/, metrics/,
          adapter/), their wiring (internal/dependencies/), the migrations
          (internal/migration/), the generic code (pkg/), the
          tools, configuration (config/), the game content (data/), and the
          contracts (api/, testdata/)
web/      the browser client: Babylon.js, React, Vite, TypeScript
infra/    how it runs: Docker Compose, the nginx config, the Grafana stack, and
          production on AWS (deploy/, terraform/; deploy/README.md is the runbook)
docs/     the product design, the proof-session checklist
```

The server is the reference for everything the two sides share: the client
generates its game data from `server/data/` and its error codes from
`server/testdata/errors/codes.json`, builds its maps from there, and its tests
check `server/testdata/` (the message golden files, the movement vectors, the
error codes). The root `Makefile` drives all three parts.

## Build and run

```bash
make up        # everything: Postgres, the migrations, the game and the client; the game at http://localhost:4173
make up OBS=1  # the same, plus Grafana at http://localhost:3000 over the game's metrics, logs and traces
make smoke     # a client signs up, enters the world and moves, against the running stack
make edge      # nginx limits each client address, the server does not (uses up the login allowance for a minute)
make bots      # the proof session: 4 bots play for 30 minutes (BOTS_DURATION) toward their first classes, and the promotions and tick p99 are printed (read from the game's ops port, 9100)
make testers   # the test accounts below, high level and ready to play, on the running stack
make down      # stop everything and drop the database volume
```

`make up` is the one command: it works from a clean clone with Docker and
Compose only, the client included: Docker Engine 25 or newer and Compose
2.24 or newer, for the health checks' `start_interval` and the optional
`env_file` (`required: false`). The `web` image builds the client with
Node and serves it with nginx, which passes `/api` and `/ws` to the
game, so the browser sees one origin. Testers on the same network open
`http://<this machine's LAN address>:4173`. When another program owns a
port the stack publishes, set `FINGA_WEB_PORT` (4173),
`FINGA_PORT` (8080), `FINGA_OPS_PORT` (9100) or
`FINGA_POSTGRES_PORT` (5432) in `infra/.env` (copy `infra/.env.example`).
The game, its migrations and the client ship together: a mix of versions is
not supported. A contract can change its meaning without changing its shape,
which `make breaking` cannot see, so a commit that does is marked `!` with a
`BREAKING-CHANGE:` footer. On a running stack `make up` builds first, then
stops the game, which saves its players as it stops, and starts the new one.

### Test accounts

`make testers` keeps these accounts on the running stack (the one `make up`
made, or `COMPOSE_PROJECT_NAME`'s), each with the password `testers-only`:

| Username        | Character      | Ready for                                                                                       |
| --------------- | -------------- | ----------------------------------------------------------------------------------------------- |
| `test_warrior`  | TestWarrior    | high-level play: a Warrior at the level cap (30), in town                                       |
| `test_thief`    | TestThief      | the same as a Thief                                                                             |
| `test_bowman`   | TestBowman     | the same as a Bowman                                                                            |
| `test_magician` | TestMagician   | the same as a Magician                                                                          |
| `test_promote`  | TestPromote    | a promotion: a level 10 Beginner whose Warrior's Trial is done; hand it in, then promote         |
| `test_new`      | TestNew        | the start: a level 1 Beginner                                                                   |

The four at the cap have their stat points spent by their class's split and
their skill points as the bots spend them. They wear the best gear each slot
takes at their level, hold a stack of White Potions, and start with full energy.
TestPromote holds the same stack. Each one with skills gets a skill bar, if
its bar is empty: its main skill, then its chain roots, then its other active
skills, up to six. A passive, a follow-up, or a skill of the other damage type
than its class's attack stays off. A bar you arranged is kept. Each starts at full HP: once points and gear
raise its maximum, it drinks potions up to it, as a player would.
Accounts and characters are made the way a player makes them. Levels and
items are written through the game's private admin API, which calls the
modules that own them as the world does, so the item checks hold. It acts
only on the logged-in account's own characters, and sets a level only while
the character is offline. It listens only when `admin.enabled` is set:
Compose's dev stack and `make run` set it, and production pins it off, which
`make prod-check` checks in CI. **While it is on, any player session on that
stack can grant itself items and levels**, so keep it to stacks you test on.
Call it with the session's current token: a WebSocket join rotates the
token, and the one it replaced counts as reuse, which ends the session.

A wiped stack (`make down`, or a fresh database after a breaking change) loses
them: run `make testers` again for the same accounts. On a stack that has
them it changes nothing, but it logs each one in to check, which ends a
session open on that account. It runs in a one-off container on the stack's
own network and refuses a game that isn't on this machine. Under `make run`,
run it as `cd server && go run ./cmd/tools/testers`.

Without Docker, run Postgres yourself, start the binaries, and serve the
client with the Vite dev server (see Client):

```bash
make run   # exports server/.env, applies the migrations to FINGA_DATABASE_URL, then runs the game (cmd/finga)
```

The browser talks to nginx, and nginx to the game, `cmd/finga`: every module
in one process. It serves REST under /api and the WebSocket at /ws on
:8080, /healthz, /readyz and /metrics on its ops port, and, when
`admin.enabled` is set, the private admin API `make testers` writes through:

| Process         | Ports                                         | On the host with `make up`                                                     |
|-----------------|-----------------------------------------------|--------------------------------------------------------------------------------|
| web (nginx)     | 80: the client; /api and /ws to the game      | 4173 (`FINGA_WEB_PORT`): open this one                                         |
| finga           | 8080: /api, /ws; 9100: ops; 9200: admin       | 8080 (`FINGA_PORT`), for `make smoke` and `make bots`; 9100 (`FINGA_OPS_PORT`), for /healthz, /readyz and /metrics, which `make bots` reads; 9200 stays on the Compose network |
| Postgres        | 5432                                          | 5432 (`FINGA_POSTGRES_PORT`)                                                   |
| Vite dev server | 5173 (`npm run dev`)                          | not in Compose; for working on the client                                      |

Under `make up` nginx reaches the game on the Compose network as
`finga:8080`, and testers its admin API as `finga:9200`; only the ports in
the last column are published, all but the client's on 127.0.0.1. Under
`make run` every port is on localhost, the admin API on 127.0.0.1:9200. The defaults live in
`server/config/config.yaml` (see Configuration).

Prerequisites for working on the code: Go 1.27 or newer (a C compiler for the
race detector; on Windows, for example `winget install
BrechtSanders.WinLibs.POSIX.UCRT`), make, golangci-lint v2 for `make lint`,
and Docker for the tests that run a real Postgres. `make gen` runs sqlc and
buf through the Go tools pinned in `server/go.mod`, so nothing else needs installing.

## Client

The browser client lives in `web/` (Babylon.js 9, React 19, Vite 8, TypeScript,
Zustand, Vitest). It is built step by step after the backend, the same way.

`make up` already serves the client's production build on :4173. To work
on the client with hot reload, run the dev server against the running stack:

```bash
npm --prefix web install        # once; Node 24 (web/.nvmrc)
npm --prefix web run dev        # the client on :5173, /api and /ws proxied to the game on :8080 (make up or make run)
```

`make test`, `make lint` and `make cover` run the client's scripts too
(`npm --prefix web test`, `run lint`, `run coverage`), so one command checks
both halves. The lint step includes a fixture that must be rejected by the
layer rule (the client's five layers, enforced with `import-x/no-restricted-paths`).

## Configuration

One file holds the game's configuration: the defaults in
`server/config/config.yaml`, the sections every module shares first
(`http`, `ops`, `admin`, `shutdown_grace`, `log`, `tracing`, `database`, `data_dir`), then
one section per module, each checked by its Go type in `server/config/`, a
file per module. Migrate keeps its own
file in `server/cmd/migrate/config/`. Every binary reads the whole file
from where it runs, `server/`, and refuses a key in the file that no field
names. Any key can be overridden by an environment variable named `FINGA_` plus its path in
upper case: `FINGA_DATABASE_URL`, `FINGA_HTTP_ADDR`,
`FINGA_WORLD_TICK_RATE_HZ`. A `FINGA_` variable that overrides no key
is ignored, with a warning at startup, so a typo shows in the log. The
binaries read their file and their environment, nothing else. For local overrides, copy `server/.env.example`
to `server/.env` (git-ignored): `make up` passes it to the game's container
(Compose's `env_file`; migrate takes only the database settings) and `make
run` exports it before starting the game. A
git-ignored `config.local.yaml` beside `config.yaml` replaces it, and
`CONFIG_PATH` names any file. Nothing committed is a secret.

The game data in `data_dir` is loaded once. `cmd/finga` serves players at
`http.addr`, its health and metrics at `ops.addr` (9100), and the admin API
at `admin.addr` (127.0.0.1:9200) when `admin.enabled` is set; `database.max_conns`
(60) sizes its one pool. The modules' sections:

| Section     | Keys                                                                              |
|-------------|-----------------------------------------------------------------------------------|
| `ws`        | `hello_timeout` (5s), `command_queue` (64): each WebSocket connection. Players are served at the shared `http.addr` and `http.cors_origins` |
| `http.account_limit` | `per_second` (2), `burst` (10): each account's REST bucket, beside the listener's `addr` and `cors_origins` |
| `account`   | `password` (`time`, `memory_kib`, `threads`, `concurrent`, `wait`), the Argon2id cost; `sessions` (`keep` 720h, `prune_*`); `connections` (`join_timeout` 5s, `check_interval` 1m), the live connections |
| `item`      | `idempotency_keys` (`keep` 24h, `prune_*`); `outbox` (`published_keep` 24h, `unpublished_keep` 168h, `prune_*`) |
| `world`     | `tick_rate_hz` (20), `checkpoint_interval` (30s), `flush_timeout` (10s), `item_calls.workers` (8), `item_calls.batch_max` (32, at most the item module's 32) |
| `social`    | `members` (`keep` 1h, `prune_*`)                                                  |

Account, character and item use the shared `database`; migrate reads
`database` and `log` from its own file.

## Tests

```bash
make test    # every test, with the race detector
make cover   # coverage report over server/internal/ (the shared code and the modules), server/pkg/ and the composition roots; fails below 80%
make lint    # golangci-lint (sloglint, depguard import directions, revive, staticcheck) and buf lint
make fmt-go  # rewrites the Go files as the formatters want them (gofmt, goimports, golines at 120), pass after pass until none changes anything; make lint fails on a file it would change
make breaking   # buf breaking: the client contract against the previous commit
make smoke   # the packaging check, against a running stack
make edge    # nginx limits each client address, the server does not; run it last
```

The tests that need a database start a Postgres container through
Testcontainers, one per package (set `PGTEST_URL` to use a server you run
yourself). `make test-go` and `make cover-go` start one for the whole run
instead, through `cmd/tools/pgtest`, and remove it when the run ends. Among them:

- property tests over the inventory rules (`pgregory.net/rapid`) with the
  Stage 1 item invariants checked after every run;
- the map tick under `testing/synctest`, with the instance's random source
  fixed so a fight replays exactly;
- end-to-end rows per Stage 1 feature in `server/test/`, each named after
  its feature, against the server built the way production builds it, on
  the harness in `server/test/e2etest`;
- the crash test (`TestCrashDuringPickups`): the game built and run as its
  own process from `cmd/finga`, three test clients looting while the item
  module beside it keeps swapping their weapons, the game killed without
  warning and restarted, every client reconnected and welcomed with what the
  database holds, and the item invariants checked;
- the item failure test (`TestGrantsTheItemModuleFailsLandOnceEach`, in
  `internal/dependencies`, beside the builders it wires the failing module
  through): the world's grants meet an item module that fails some calls,
  before and after they commit, and every drop lands once. CI runs both with
  `make test`.

## Architecture at a glance

Six modules in one Go module in `server/`, run as one process, `cmd/finga`,
each calling the others' facades, the packages at `server/internal/application/<name>`;
Compose and the deploy run that one binary:

- **The players' side** is the only public entry, on Gin: REST under `/api`
  (contract in `server/api/openapi.yaml`, checked for drift by a test) and the WebSocket
  at `/ws` (binary Protobuf messages defined once in
  `server/api/proto/client/v1/` and generated for Go and TypeScript, with an
  example of each in `server/testdata/contracts/`). It is the handler layer,
  `server/internal/handler`: `transport` holds what the handlers share (the HTTP
  engine and its edge middleware, the WebSocket server, its read loop with the
  per-account and per-message rate limits and the per-connection command queue,
  the outbox, and the registry a module adds its routes to), and
  each module's own handler, `handler/<module>`, holds its WebSocket messages and
  routes (`ws.go`) and its HTTP routes (`http_*.go`); the pushes to the client are
  in `server/internal/push`, not in the handlers. A handler holds no database and
  no game rules: each message type is one route, which names its queue (commands
  or actions), its limit group and whether it opens no trace (the three hot
  actions), and one handler that turns the message into a call on its own
  module's facade, the identity taken from the connection, never from the message, and the module's result into
  the reply. The read loop looks the route up, charges its limit and queues the
  message (Hello only first, Ping answered there); each queued message then runs
  one chain, in order: measured, traced, dropped if the Hello failed, given its
  time, then the handler, and the answer, which is sent exactly when the message
  carries a request ID; the answer is all the chain sends. A module's
  events (the inventory a command changed, a wardrobe piece an item gave) reach the
  player as the module's own types, in the module's own stream; the players'
  followers find the connection and tell the player what happened through the
  connection's outbox (`internal/outbox`, which writes what `internal/push` made
  of the Welcome, the events and why the session ends), in protocol messages and close codes. Players join through the world, whose
  events arrive on one delivery stream per server; when that stream breaks (a
  full queue closes it), every socket stays open and each player is joined again.
  The transport's error table (`internal/handler/transport`) turns the kernel
  rule a module's failure carries into what a client sees: a six-digit code
  (440002, `PARTY_FULL`), to which the REST handler adds the rule's HTTP status
  and a message for developers; a failure it does not know answers `INTERNAL` and
  is logged. The kernel declares each rule as a plain error; its code, name,
  status and message are one row in its module's handler
  (`internal/handler/<module>/errors.go`). A code's first two digits are its area (10 requests, 11 accounts, 12
  characters, 22 items, 33 the world and quests, 44 parties and chat, 55 PvP), and
  each area counts up; a code is never reused. The client words
  every code itself, and one it doesn't know shows its number. On SIGTERM the
  server turns unready, tells every connection to reconnect (Kicked
  `server_restart`), then stops.
- **`account`** holds accounts and sessions. Its sessions stream tells the
  players which connections to close when a session ends.
- **`players`** (`internal/players`) are the players connected to this server,
  and the one package nothing calls, so it can call the modules over their adapters:
  the Hello's join, the Welcome (built through `internal/push`), the registry of live connections, the routing of
  the modules' streams to them, the session check and the drain. It checks tokens
  through its own session ports, served by its adapter over the account module.
- **`character`** holds the characters: REST lists and creates them through
  it, and the world loads them on join and saves checkpoints and level-ups
  to it. A new character's starter items are granted through the item
  module after the character commits.
- **`item`** holds the items: append-only history, where every change is an
  item event and three invariant checks, run by the tests
  (`internal/repository/item/itemtest`), tie quantities to events. Grants, loots,
  discards, uses and hand-ins also write an event to the outbox, for Stage
  2's relay to publish. A published row is deleted a day after
  `published_at`. In Stage 1 nothing publishes, so `outbox.unpublished_keep`
  deletes unsent rows after 7 days. When the relay arrives, set it to 0
  (off), or the deletion loses events the relay hasn't sent.
- **`world`** runs one actor per map at 20 Hz: inputs applied in sequence
  order, movement in fixed sub-steps shared with the client as test
  vectors, mobs, combat, EXP, drops, portals, and a delta to every player
  each tick. A tick never waits on another module: pickups go to the
  item-call worker pool, which calls the item module with the drop's ID as
  the idempotency key, and the result comes back as an inbox message;
  checkpoints go to the character module from the persistence worker;
  party membership is a local copy fed by the social module.
- **`social`** holds the parties and chat, in memory behind a store port
  that a Redis or Postgres repository can replace: it delivers party
  state, invites and party chat to each member's server on its own stream,
  and feeds the world's party copy on its memberships stream.

Inside account, character, item, world and social, the root package is
the module's facade, its contract: Go types for its requests, results and
events, and a method per call. A module that streams owns the stream's hub, and
`Subscribe` hands a subscriber its own events. Failures reach callers as kernel errors: a
`kernel.Rule` per contract reason, or `transient.ErrUnavailable`, which
a later try may clear. No retry passes a rule but a retryable one, a
module busy or stopping, which is transient too.
`server/internal/dependencies` is the game's composition root, a file per
module, and the one package that imports every layer of every module (the
end-to-end tests build the whole game from it, exactly as production does);
`server/internal/jobs` is the process manager: every module's background jobs, a file a module, added to the process once the modules are built; `cmd/finga` loads the configuration and runs it. Each module's section of
`server/config/config.yaml` has its type in `server/config/`, a file per
module. A module's other code sits in the layers, one package per module in
each: `internal/model/<name>` (entities, value types and the errors),
`internal/application/<name>/...` below its facade (the use cases, and the
ports they need),
`internal/repository/<name>` (Postgres through sqlc and pgx, no business
rules in SQL), `internal/adapter/<name>` (its adapters over the facades of
the modules it calls), `internal/metrics/<package>` (the Prometheus of a package that reports, built by the wiring and handed in as its observer) and `internal/handler/<name>` (its REST routes and WebSocket
messages, over `internal/handler/transport`); imports point inward, to
`model`. The migrations are one goose sequence for every module, in
`internal/migration` with one version table, and sqlc gives each module's
queries only its own files. depguard keeps each module's packages below its
facade its own, and checks the rest of the import direction: composition
roots → modules → the shared
kernel (`internal/model/kernel`, `internal/model/gamedata`, `internal/model/sim`,
`internal/model/progression`) → `pkg/`, the generic parts (config loading, the
transaction helper with retries on `cenkalti/backoff`, idempotency keys, the outbox, keyed rate
limits on `golang.org/x/time/rate`, the tick loop, the WebSocket connection and its message router, typed IDs, the
stream hub the modules' subscribers follow, Testcontainers glue).

- **Persistence**: character state checkpoints every 30 s and on level-up,
  map change and logout; items never wait for a checkpoint. Sessions are
  opaque tokens stored hashed, rotated on every Hello, with reuse detection
  and a sliding expiry.

## How this was built with AI

The backend was written step by step with an AI coding assistant, under a
few rules: write the tests first, build only the step's scope, keep `make
test`, `make lint` and `make cover` green, and make one commit per step.

The git history is the trail: each step is one Conventional Commit
(`feat:`, `fix:`, `refactor:`, `docs:`, ...) whose message says what changed,
why, and how it was verified.
