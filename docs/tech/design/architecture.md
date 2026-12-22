# Architecture overview

How the repo fits together and how the game runs, in one page. It describes the code on main and keeps to the big shapes; each section ends with where to read more. Why the server is one binary of modules, and not six services, is in [One binary: a modular monolith](../modular-monolith.md) and is not repeated here.

The rule behind the split of work is in [docs/tech/README.md](../README.md): **the client computes, the server validates.** The client works out what is only for display and what it can derive from game data and state it already holds. The server checks every action, and computes whatever grants or changes state.

## 1. The parts

- **The server** is Go, one binary: `server/cmd/finga`. It serves the game's REST API and WebSocket, runs the world, and talks to Postgres. `server/cmd/migrate` is a one-shot job that applies the schema; `server/cmd/tools` holds the developer tools (the bot, the test accounts, the region and map bakers, the test Postgres).
- **The web client** is in `web/`: React for the windows, Babylon.js for the 3D world, zustand for state, Vite to build. It talks to the server over one WebSocket and a small REST API. The same Protobuf messages (`server/api/proto/client/v1/client.proto`) generate the Go and the TypeScript types.
- **Postgres** holds accounts, characters, items and PvP ratings. One database, one migration sequence.
- **Infra** is `infra/`. `docker-compose.yml` runs Postgres, the migration, the game and the web client on one machine. `nginx/` serves the client and passes `/api` and `/ws` to the game, so the browser sees one origin. `obs/` is the observability stack (metrics, logs, traces). `deploy/` is production on AWS behind Cloudflare, and `terraform/` builds that side.

The game process opens up to three listeners: the public one (`/api`, `/ws`), a private admin API when it is enabled, and an ops one (`/healthz`, `/readyz`, `/metrics`).

Code: `server/cmd/`, `web/`, `infra/README.md`, `server/api/`.

## 2. The server's layers and modules

The server's code is in `server/internal`, in layers. Each layer owns one kind of thing, and imports point inward. `server/.golangci.yml` (the depguard rules) holds them.

| Layer | Owns |
| --- | --- |
| `model/` | The rules and state of the game, with the shared kernel (`kernel`, `gamedata`, `sim`, `progression`, the map packages). Imports no other layer. |
| `application/` | Each module's use cases, behind its facade. It declares the ports it needs (its `Store`, its `Push`) and never imports `infra`. |
| `adapter/` | Where one module calls another: small in-process adapters that serve a module's ports with other modules' facades. |
| `handler/` | The protocol edge: REST and WebSocket routes, error codes, the wire protocol. A handler calls its own module's facade, never storage. |
| `infra/` | What implements the ports: `repository` (Postgres through sqlc), `push` (the way out to connections), `metrics`, `migration`. Nothing above imports it. |
| `startup/` | `wiring` builds every module and connects them, `jobs` adds the background jobs, `process` runs the one process. The only layer that sees everything. |

Beside them: `pkg/` holds code that knows nothing of the game (the tick loop, the WebSocket library, the database helpers, panic recovery), and `internal/client` is the Go game client that the bot, the test accounts and the end-to-end tests use; no server package imports it.

The direction: `model` ← `application` ← `adapter` and `handler` ← `startup`, with `infra` implementing application's ports and wired in by `startup`. A module's inner layers are private to it, so another module reaches it only through its facade.

| Module | What it does |
| --- | --- |
| `account` | Accounts, passwords, login sessions, settings. |
| `character` | The characters, their quests, skills and checkpoints. |
| `item` | Items with an append-only history, inventory, equipment, wallet, shops, trade, the marketplace, the wardrobe, enhancement. |
| `world` | The maps: one actor per map or channel, with movement, combat, mobs, loot, parties' view of the map, and PvP match maps. It has no tables; it saves through `character`. |
| `social` | Parties, invites and chat. Its store is in memory. |
| `pvp` | The matchmaking queue, bots, ratings, match history and arena builds. |
| `online` | The players connected to this server: the registry of connections, the Hello and join, the Welcome, the session check and the drain. It sits above the other modules, which stay peers. |

Code: `server/.golangci.yml`, `server/internal/application/<module>/`, `server/internal/adapter/`.

## 3. A message's path

```mermaid
flowchart TD
  B[Browser] -->|WebSocket frame| R["Read loop: Hello first, Ping answered, route lookup, rate limit"]
  R -->|queue by route| Q["Commands or Actions queue, one goroutine each"]
  Q --> M["Route stack: Measured, Traced, Deadline"]
  M --> H[Handler calls its module's facade]
  H -->|world commands| W["World.OnMap: the connection's map"]
  W -->|post, or post and wait| I[Map instance inbox]
  I -->|drained each tick| T[Tick]
  T -.->|"result, if it waited"| H
  T -->|events, frames| P["The module's Push port"]
  P --> RT[Router finds the connection]
  RT --> O[Outbox, then the connection's writer]
  O -->|message| B
  H -->|returns the result or error| M
  M -->|"then the answer, if the message has a request ID"| O
```

The read loop is `handler/transport/ws/connection.go`. It runs on the connection's read goroutine, and only does the cheap checks:

- The first message must be Hello, and only the first. Anything else closes the socket with a kick.
- Ping is answered there, within its own rate limit.
- A message type with no route is queued to be refused as not implemented, behind the commands queued before it.
- A route may name a limit group. The connection keeps a token bucket per group, sized for the world's tick rate; a message over its limit is refused as `rate_limited`.

The rest of the message waits in one of two queues, each run in order on its own goroutine. Every route names its queue; `NewServer` returns an error for one that names none. **Commands** is for most messages. **Actions** (inputs, attacks, skills) start once Hello is answered and never wait behind a command that is waiting on a module. A full queue refuses with `rate_limited`.

The queued message runs through its route's stack (`routes.go`, `chain.go`). The stack is nested calls on one goroutine, not parallel work: each step does its part, calls the next, waits for it, then finishes its own part on the way out.

```text
Measured                 starts the clock, names the command
  Traced                 opens the trace
    Deadline             sets the time limit
      handler            calls its module's facade
    Deadline             ends the limit
  Traced                 ends the trace
Measured                 counts and times it by the code it ends with
```

What runs side by side is the two queues: in order within a queue, in parallel between them. There are two stacks. **Default** is all three steps, and most routes use it. **Hot** drops Traced, and inputs, basic attacks and portal entry use it, since they only queue work. The answer is sent after the stack, exactly when the message carries a request ID: `ok`, the handler's own response, or the failure's code. A panic in a chain becomes an internal-error answer and the connection stays open.

A world command goes through `World.OnMap`, which finds the map the connection's character is on and hands the command to that map's instance. What the server sends beyond the answer (state changes, frames) goes out by push (section 6), not through the answer.

Code: `server/internal/handler/transport/ws/` (`connection.go`, `routes.go`, `chain.go`), `server/internal/handler/<module>/ws.go`, `server/internal/application/world/world/commands.go`.

## 4. Map instances

Each map, and each channel of a big region, is one instance: one goroutine with an inbox and a fixed tick. The tick rate is 20 Hz (`world.tick_rate_hz`). Nothing else touches the instance's state, so there are no locks inside a map.

- **Commands are queued or waited for.** A command is a message posted to the inbox without blocking; a full inbox answers `map_busy`. A command that needs its outcome posts a message carrying a done channel and waits for it, for the caller's context. Inputs and attacks only post.
- **A tick** (`pkg/tick` calls `Step` every interval) reads the clock once, drains up to 1,024 inbox messages, then moves the bodies, advances the mobs, lands effects, settles outcomes and loot, and tells its players: their HP, quests, the parties, and one frame each of what changed near them.
- **The tick never waits** on the database or on another module. Item calls go to a worker pool; checkpoints go to the character module from a separate saving task.
- **Channels.** A region has several channels, picked for a player by free room and by where their party is; in an open region the first never closes, and the rest open as the first fills and close when idle; a place below has no fixed first, and all its channels close once idle.
- **Moving between maps** is a hand-off. The old map marks the player in transit and `World.Transfer` lands them on the new one, on its own goroutine, so the old tick never waits. A player who cannot land in time is detached, and the server joins them again.

Code: `server/internal/application/world/instance/` (`instance.go`), `server/pkg/tick/`, `server/internal/application/world/world/` (`channels.go`, `transfer.go`).

## 5. Sessions

- **The token.** Logging in (REST) issues a random token and starts a session. The server keeps only its hash. A session ends after 7 days unused, and never lives longer than 30 days from login. Starting a session ends the account's older one, so an account has one session at a time, and tells its connection to leave.
- **Hello** (the account's WebSocket handler calls `application/online/hello.go`) turns a token into a player on a map. It validates the token, joins the character to the world, builds the Welcome (character, inventory, quests, missed PvP matches), rotates the token and puts the new one in the Welcome, and makes this connection the character's. The newest connection of a character wins; an older one is ended as `logged_in_elsewhere`. The rotation comes last, so a Hello that fails leaves the client's token as it was, and the retired token still works for 60 seconds, so a retried Hello after a lost Welcome succeeds. Reusing it after that revokes the session.
- **The registry** (`connections.go`) holds the connected players and finds one by connection, account, character or login session. It is the only writer of the push router's address book.
- **The keeper** (`keeper_check.go`, `keeper_drain.go`) asks the account module every minute whether each login session still holds, and ends those that ended. On a restart its drain refuses new connections, ends open ones with `server_restart`, and waits for them to close.
- **The client keeps its token in memory only** (`web/src/net/token.ts`), as the single copy. A REST call with a token older than the last Hello would revoke the session.

Code: `server/internal/application/account/sessions.go`, `server/internal/application/online/`.

## 6. Push

Every module tells a player the same way: its application declares a `Push(to kernel.Address, event) bool` port, and the wiring fills it from `infra/push`. The event is the module's own type, so no module knows the wire protocol.

- **The address.** `kernel.Address` names a character, a connection, an account or a login session.
- **The router** is the address book: it finds the connection an address names, under a read lock, and writes the event's message to that connection's outbox. It returns whether a connection was there to hear it. The world's map uses that answer: a refused push means the player is gone, and the map drops them. The registry is the book's only writer, and a closed connection leaves it only after its leave has reached the modules.
- **The message** package turns each module's events into the client's messages. A world frame is cut for each recipient; its parts are encoded once and shared by everyone who sees them.
- **The outbox** is one connection's sending side. It holds deliveries back during a join until the Welcome is out, keeps the world's tick numbers growing across a rejoin, never blocks, and ends the connection once. World events are encoded by the connection's writer, not by the map's tick.

Code: `server/internal/infra/push/` (`router.go`, `outbox.go`, `message/`), `server/internal/model/kernel/address.go`, each module's `ports.go`.

## 7. REST

REST is for what needs no live connection: signing up and in, and reading or saving things outside a map. Everything in play goes over the WebSocket.

- Public, under `/api`: register (`POST /accounts`) and login (`POST /sessions`).
- With a session: log out (`DELETE /sessions/current`, `DELETE /sessions`), account settings, the character list, create and skill bar, the wardrobe, and the PvP profile, arena build and leaderboard.
- **The admin API** is a separate listener, private to the network, with the modules' admin routes. The test-account tool writes through it; production keeps it off.

Each module's handler adds its routes (`http_rest.go`). Its failures are rows in one error table (`handler/transport/errors.go`) that give each a six-digit code and a name, and a REST module adds a status table (`rest/status.go`) that gives a code its HTTP status; a client-caused failure with no row answers 409. The contract is `server/api/openapi.yaml`, checked by a test for drift.

Code: `server/internal/handler/transport/rest/`, `server/internal/handler/<module>/http_*.go`, `server/api/openapi.yaml`.

## 8. Data and process

- **Postgres per module.** `account`, `character`, `item` and `pvp` each have a repository in `infra/repository/<module>`: hand-written queries in `queries/` that sqlc turns into Go, over one module's tables only. `social` keeps its parties in memory, and `world` has no tables. The migrations (goose, one sequence for every module) are embedded in `infra/migration`. A transaction is opened by the application: `Store.InTx(ctx, fn func(tx Tx) error)`, with one flat `Tx` per module.
- **Wiring** (`startup/wiring`) builds the modules in the order they call each other, gives each its Store, ports and observer, and connects the adapters.
- **The process** (`startup/process`) runs everything the game starts: the listeners and the tasks. A **vital** task owns live game state (the maps' ticks, the saves, the item-call workers); if it fails, the process shuts down and Compose restarts it. A **restartable** task keeps no live state of its own and restarts with backoff. A panic is recovered where the work came in and counted.
- **Background jobs** (`startup/jobs`) add each module's tasks: retention sweeps, the market's expiry, the pvp matcher, the keeper's session check. Most run a step on a timer with `runEvery`.
- **Shutdown** on SIGTERM or SIGINT: readiness drops, the drain steps run (the keeper kicks every player with `server_restart`), the listeners stop, then the tasks. The client reconnects to the new process.

Code: `server/internal/infra/repository/`, `server/internal/infra/migration/`, `server/sqlc.yaml`, `server/internal/startup/`, `server/cmd/finga/main.go`.

## 9. The client

The client follows the rule from the top: it computes what it can, and the server decides.

- `web/src/net`: `socket.ts` (the WebSocket: Hello, requests with ids, reconnect with backoff, the idempotency keys), `rest.ts` and `token.ts`. It knows no store and no game.
- `web/src/protocol`: the generated message types, the codec, and `expand.ts`, which turns a frame's steps back into whole views.
- `web/src/sim`: the movement rules in TypeScript, op for op with `server/internal/model/sim`, pinned by shared test vectors. The player's body is stepped ahead of the world on it (`game/systems/prediction.ts`) and set right from each frame's state for its last input.
- `web/src/game`: the world. `world3d` draws it (Babylon.js: terrain, figures, effects), and `systems` run each frame.
- `web/src/state`: zustand stores, one per concern (inventory, party, pvp, character and so on).
- `web/src/app`: the wiring. `handlers/` turn each server message into store updates, and the windows and the game mount sit here.
- `web/src/features`: the UI, a folder per window (inventory, skills, market, party, pvp, quests and the rest).

Code: `web/src/net/`, `web/src/sim/`, `web/src/game/`, `web/src/state/`, `web/src/app/`, `web/src/features/`.
