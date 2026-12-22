# Architecture overview

How the repo fits together and how the game runs, one picture a section. It describes the code on main and keeps to the big shapes. Why the server is one binary of modules, and not six services, is in [One binary: a modular monolith](../modular-monolith.md).

The rule behind the split of work is in [docs/tech/README.md](../README.md): **the client computes, the server validates.**

## 1. The whole system

```mermaid
flowchart LR
  B["Browser: React, Babylon.js"] -->|"HTTPS, WSS :443"| CF["Cloudflare: DNS, proxy"]
  subgraph host ["EC2 host, Docker Compose"]
    N["nginx: static client"]
    subgraph game ["game"]
      PUB["public :8080: /api, /ws"]
      OPS["ops :9100: healthz, readyz, metrics"]
      ADM["admin :9200: off in production"]
    end
    MIG["migrate: one-shot"]
    PG[("Postgres")]
    subgraph obs ["obs stack: off in production"]
      AL["Alloy: scrapes, tails logs, relays traces"]
      ST["Mimir, Loki, Tempo"]
      GR["Grafana"]
    end
  end
  CF -->|"HTTPS :443, Cloudflare IPs only"| N
  N -->|"HTTP :8080: /api, /ws"| PUB
  game -->|"SQL :5432"| PG
  MIG -->|"schema, SQL :5432"| PG
  AL -->|"scrapes :9100"| OPS
  game -->|"traces, OTLP gRPC :4317"| AL
  AL -->|"push"| ST
  GR -->|"queries"| ST
```

- Locally there is no Cloudflare or TLS: the browser reaches nginx on `:4173`, and the obs stack is its own Compose project (`make up OBS=1`).
- Production leaves obs off (`COMPOSE_PROFILES` is empty in `prod.env`) and the admin listener off; only nginx's 443 is open, to Cloudflare's addresses.
- The client and the server share one schema: the Protobuf messages in `server/api/proto/client/v1/client.proto` generate the Go and the TypeScript types.
- `server/cmd/tools` holds the developer tools: the bot, the test accounts, the region and map bakers, the test Postgres.

Code: `infra/docker-compose.yml`, `infra/nginx/finga.conf`, `infra/obs/`, `infra/README.md`, `server/cmd/`, `web/`.

## 2. Deploy

```mermaid
flowchart LR
  TF["Terraform"] -->|"writes secrets"| PS[("SSM Parameter Store")]
  GHA["GitHub Actions: ci passed on main"] -->|"push images"| ECR[("ECR: images by commit")]
  GHA -->|"upload infra bundle"| S3[("S3: infra bundle")]
  GHA -->|"SSM Run Command"| CR["compose-release, on the host"]
  CR -->|"fetches the bundle"| S3
  CR --> DS["deploy.sh"]
  DS -->|"reads secrets"| PS
  DS -->|"pulls images"| ECR
  DS --> DC["Docker Compose: stop, up, health checks"]
```

- Every image is tagged with the commit and built once; the bundle is `infra/` without Terraform, so the deploy logic always matches its release.
- `deploy.sh` stops the game first, brings the release up, then waits for Postgres to be healthy and the game's `/readyz` to answer.
- Terraform builds the instance, the registries, the roles and the Cloudflare side. Nothing secret is in the repo or the images.

Code: `.github/workflows/deploy.yml`, `infra/deploy/` (`README.md` has the rest), `infra/terraform/envs/prod/main.tf`.

## 3. The server's layers and modules

```mermaid
flowchart LR
  startup["startup: wiring, jobs, process"] --> handler
  startup --> adapter
  startup --> infra
  handler["handler: REST, WebSocket"] --> application
  adapter["adapter: module to module"] --> application
  application["application: use cases, ports"] --> model["model: rules, state, kernel"]
  infra["infra: repository, push, metrics, migration"] -.->|"implements ports"| application
  pkg["pkg: knows nothing of the game"]
```

```mermaid
flowchart TD
  online["online: connections, Hello, session check"]
  online --> account & character & item & world & social & pvp
```

- Imports point inward (`server/.golangci.yml` holds the rules); `application` never imports `infra`. `internal/client`, the Go game client, is imported by no server package.
- A module's inner layers are private to it: another module reaches it only through its facade.
- `account`: logins and sessions. `character`: characters, quests, skills, checkpoints. `item`: items, inventory, trade, market. `world`: the maps, with no tables. `social`: parties and chat, in memory. `pvp`: queue, ratings, matches.

Code: `server/.golangci.yml`, `server/internal/application/<module>/`, `server/internal/adapter/`.

## 4. A message's path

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

- **The read loop** only does the cheap checks: Hello first and only once, Ping answered, an unrouted type refused as not implemented, a token bucket per limit group (over it, `rate_limited`).
- **Two queues**, each in order on its own goroutine. Every route names its queue. **Actions** (inputs, attacks, skills) never wait behind a command waiting on a module. A full queue refuses with `rate_limited`.
- **The stack is nested calls on one goroutine, not parallel work.** What runs side by side is the two queues.

```text
Measured                 starts the clock, names the command
  Traced                 opens the trace
    Deadline             sets the time limit
      handler            calls its module's facade
    Deadline             ends the limit
  Traced                 ends the trace
Measured                 counts and times it by the code it ends with
```

- Two stacks: **Default** is all three steps; **Hot** drops Traced, for inputs, basic attacks and portal entry.
- The answer is `ok`, the handler's own response, or the failure's code. A panic becomes an internal-error answer and the connection stays open. Everything else the server sends goes out by push (section 7).

Code: `server/internal/handler/transport/ws/` (`connection.go`, `routes.go`, `chain.go`), `server/internal/handler/<module>/ws.go`, `server/internal/application/world/world/commands.go`.

## 5. Map instances

```mermaid
flowchart LR
  CMD["Commands: post, or post and wait"] --> IN["Inbox"]
  subgraph tick ["One tick, 20 Hz"]
    direction TB
    S1["read the clock once"] --> S2["drain up to 1,024 messages"]
    S2 --> S3["move bodies, advance mobs"]
    S3 --> S4["land effects, settle outcomes and loot"]
    S4 --> S5["tell each player"]
  end
  IN --> S1
  S5 -->|"events, one frame each"| PUSH["Push port"]
  tick -.->|"item calls"| WK["Item worker pool"]
  tick -.->|"checkpoints, from a saving task"| CH["character module"]
  tick -->|"portals, teleports, matches"| TR["World.Transfer: the new map's inbox"]
```

- One goroutine per map or channel owns its state, so there are no locks inside a map. A full inbox answers `map_busy`.
- The tick never waits on the database or on another module.
- A region has several channels, picked by free room and by where the player's party is. A transfer is a hand-off on its own goroutine; a player who cannot land in time is detached and joined again.

Code: `server/internal/application/world/instance/` (`instance.go`), `server/pkg/tick/`, `server/internal/application/world/world/` (`channels.go`, `transfer.go`).

## 6. Sessions

```mermaid
sequenceDiagram
  participant C as Client
  participant R as REST handler
  participant O as online
  participant A as account
  participant W as world
  C->>R: login
  R->>A: start a session, ending the older one
  R-->>C: token
  C->>O: Hello with the token, over the WebSocket
  O->>A: validate the token
  O->>W: join the character to a map
  O->>A: rotate the token, last
  O-->>C: Welcome, with the new token
  Note over C,O: the connection drops
  C->>O: Hello with the new token, retried with backoff
  Note over O: a retired token still works for 60 s
```

- The server keeps only the token's hash. A session ends after 7 days unused or 30 days from login, and an account has one session at a time.
- The newest connection of a character wins; an older one ends as `logged_in_elsewhere`. The rotation comes last, so a failed Hello leaves the token as it was; reusing a retired token after the 60 s revokes the session.
- `online` holds the registry of connections (the push router's only writer) and the keeper: a session check every minute, and on a restart a drain that ends every connection with `server_restart`.
- The client keeps its token in memory only (`web/src/net/token.ts`).

Code: `server/internal/application/account/sessions.go`, `server/internal/application/online/`.

## 7. Push

```mermaid
flowchart LR
  MOD["A module: world, item, pvp, social, account"] -->|"Push(to, event)"| PORT["Its Push port"]
  PORT --> RT["Router: the address book"]
  REG["online: connection registry"] -->|"the only writer"| RT
  RT -->|"the event"| OB["Outbox: one connection's sending side"]
  OB --> WR["Connection writer: encodes, and makes the world's messages"]
  WR --> SK["Socket"]
  RT -.->|"false: no connection"| MOD
```

- The event is the module's own type, so no module knows the wire protocol. `kernel.Address` names a character, a connection, an account or a login session.
- The router makes the client message of an item, pvp or social event at once; a world event is made and encoded on the connection's writer, so the map's tick never does. A refused push means the player is gone; the world's map drops them.
- The outbox holds deliveries back during a join until the Welcome is out, never blocks, and ends the connection once. A world frame is cut for each recipient, its parts encoded once and shared.

Code: `server/internal/infra/push/` (`router.go`, `outbox.go`, `message/`), `server/internal/model/kernel/address.go`, each module's `ports.go`.

## 8. REST and data

```mermaid
flowchart LR
  C["Client"] -->|"/api"| H["REST handlers of the four stored modules"]
  H --> F["Module facades"]
  F --> account & character & item & pvp
  account & character & item & pvp --> RP["Repositories: sqlc queries, Store.InTx"]
  RP --> PG[("Postgres: each module's own tables")]
  WS["Client, over the WebSocket"] --> social["social: in memory"]
  WS --> world["world: no tables"]
  world -->|"saves through"| character
```

- REST is for what needs no live connection: signing up and in, the character list, settings, the wardrobe, the PvP profile. Everything in play goes over the WebSocket.
- Failures are rows in one error table that give each a six-digit code; the contract is `server/api/openapi.yaml`, checked for drift.
- The admin API is a separate listener, private to the network; production keeps it off.
- One migration sequence (goose) for every module. A transaction is opened by the application: `Store.InTx(ctx, fn func(tx Tx) error)`, one flat `Tx` per module.

Code: `server/internal/handler/transport/rest/`, `server/internal/infra/repository/`, `server/internal/infra/migration/`, `server/api/openapi.yaml`.

## 9. The process

```mermaid
flowchart LR
  MAIN["main"] --> WIRE["wiring: builds the modules"]
  WIRE --> PROC["process: listeners and tasks"]
  PROC --> VITAL["Vital tasks: map ticks, saves, item workers"]
  PROC --> REST["Restartable tasks: jobs"]
  VITAL -->|"one fails"| DOWN["Process shuts down, Compose restarts it"]
  REST -->|"one fails"| BACK["Restarts with backoff"]
  SIG["SIGTERM"] --> S1["readiness drops"] --> S2["drain: players kicked, server_restart"] --> S3["listeners stop"] --> S4["tasks stop"]
```

- A panic is recovered where the work came in and counted.
- The jobs (`startup/jobs`) are each module's timers: retention sweeps, the market's expiry, the pvp matcher, the session check.
- The client reconnects to the new process.

Code: `server/internal/startup/`, `server/cmd/finga/main.go`.

## 10. The client

```mermaid
flowchart TD
  SRV["Server"] <-->|"WebSocket, REST"| NET["net: socket, rest, token"]
  NET --> PR["protocol: codec, expand"]
  PR --> HD["app/handlers: message to store update"]
  HD --> ST["state: zustand stores"]
  ST --> FE["features: one folder per window"]
  ST --> GM["game: world3d draws, systems run each frame, prediction"]
  GM --> SIM["sim: the movement rules"]
  FE -->|"requests"| NET
  GM -->|"inputs"| NET
```

- `net` knows no store and no game. `protocol` holds the generated types and `expand.ts`, which turns a frame's steps back into whole views.
- `sim` is the movement rules in TypeScript, op for op with `server/internal/model/sim`, pinned by shared test vectors. The player's body is stepped ahead of the world on it and set right from each frame.

Code: `web/src/net/`, `web/src/protocol/`, `web/src/sim/`, `web/src/game/`, `web/src/state/`, `web/src/app/`, `web/src/features/`.
