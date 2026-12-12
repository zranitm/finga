# One binary: a modular monolith

> **Status: approved · 2026-11-13.** The high-level design for merging the six services into one process, with their boundaries kept as modules. It describes the code as it stands on `main` (after #68) and the change it plans. It starts after C12, when no feature branch is open.

## 1. Why

- **At this size the split costs more than it gives:**
  - It would isolate failures only for item and social, and only with degraded modes that don't exist.
  - A world restart loses its in-memory state whether or not the server keeps the socket.
  - The services already ship together: one SHA for every image, and mixed versions unsupported. Independent deploys go unused.
- **One process removes** network failures between modules, the gRPC plumbing, and five deploy units with their ports.
- **The module boundaries stay,** so a later split remains possible. Sharding the world across nodes is the one case where a separate connection tier pays off.

## 2. What has to hold

- **A module's internals stay private.** Another module reaches it only through its facade, and the rule tests enforce it.
- **The tick never waits on the database, and the read loop never blocks.** The `itemcalls` pool and its batching, world's party copy, and the transport's per-player command queue stay as they are.
- **A bug in one module doesn't take the game down.** A panic inside a call to another module becomes an error, as a gRPC call's did.
- **Every goroutine runs under `pkg/runner` or `panics.Recorder.Go`, or recovers its own panic,** so no panic goes unrecovered. A rule test enforces it over every package the binaries link:
  - the `go` keyword appears only in `pkg/panics` and `pkg/runner`;
  - every other call that starts a goroutine (`errgroup`'s and a `WaitGroup`'s `Go`, `context.AfterFunc`, `time.AfterFunc`) is a reviewed site, listed by function in the test. A new one has to be looked at before it joins the list.
  - Main had three bare `go` statements before step 1: the gateway's `go in.commands()` (`receive/inbox.go`), world's persistence goroutine (`world/world.go`), and `pkg/grpcx/server.go`'s drain hook.
  - In one process, any of them panicking would kill the game.
- **Streams keep their rules:** bounded queues, a publisher that never blocks, and a full subscriber closed, then resubscribed and resynced.
- **What players see doesn't change:** the client protocol, REST, `/ws`, and every error code stay as they are.
- **The database doesn't change:** one Postgres, each module's own migrations and goose table, and no module reading another's tables.
- **Each step is a PR with CI green,** and its docs change in the same PR.

## 3. Where it started

The codebase on main before step 1 (2026-11-13), six services over gRPC. What each step changed is in §12's "As built" notes; a "since step N" below names the step that changed a part.

- **Services:** `server/services/{gateway,account,character,item,world,social}`, each with:
  - a 20-line `main.go` calling `host.Main` (in `server/cmd/<service>` since step 2, so the service's root package can be its facade);
  - `app/` (the composition root, which the end-to-end tests reuse);
  - `config/`;
  - `internal/`;
  - migrations, for account, character and item.
- **Contracts:** one gRPC service per module, in `api/proto/internal/<svc>/v1`. Every host also serves gRPC health.
- **Who calls whom:**
  - The gateway calls account, character, item, world and social. Its `internal/clients` is about 1,130 lines without tests, with `delivery.go` mapping the streams.
  - Character calls item's `GrantStarter`.
  - World calls character's `Load` and `SaveCheckpoint`, item through the `itemcalls` pool, and social's `UpdateMember` and `Announce`. Its `internal/clients` is about 520 lines without tests.
- **Streams:**
  - world `Deliver`, social `Deliver` and account `WatchSessions` go to the gateway;
  - social `WatchParties` goes to world.
  - Each producer's facade owns a `pkg/hub` keyed by subscriber, over its own event types (since step 3). Its handler serves a subscription with `grpcx.ServeSubscription`, which sends `Subscribed{BootId}` first and converts each event to proto.
  - Consumers over gRPC use `grpcx.Follow`, which resubscribes with backoff from 100 ms to 5 s and calls `OnBreak` so the consumer resyncs. In process they use `hub.Follow` (since step 4).
- **Host** (`internal/host`):
  - `New`, `Module`, `Dial`, `Serve`, `GameData`, `Registry`, `OnDrain`, `OnClose`, `Run` and `Close`, plus the generic `Main` and `Start`.
  - `h.Module(name)` gives a module what is counted under its name: `Task`, `Database`, `ServeGRPC`, `Calls` (its facade's calls, from step 2), `Registry` and `TraceRoots`.
  - Each process has its own Prometheus registry, panic counter, gRPC metrics and tracer provider.
- **Ports:**
  - public 8080, on the gateway;
  - ops 9100 to 9105;
  - gRPC 9001 to 9005.
- **Config:**
  - A strict per-binary YAML with unprefixed keys (`ops.addr`, `log`, `tracing`, `database.url`, `data_dir`, `grpc.listen`).
  - Environment overrides are `FINGA_<PATH>`.
  - Four services load the game data separately.
- **Tests:**
  - `test/e2e_test.go` builds every service's `app` in one test process, over loopback gRPC.
  - `test/process_e2e_test.go` built the six binaries and killed and restarted world or item alone, until step 4 moved both onto `cmd/finga`.
- **Tools:**
  - `cmd/migrate` applies the three migration sets;
  - `cmd/tools/bot` is a WebSocket client that reads world's and item's metrics on 9104 and 9103 (since step 5, the game's on 9100);
  - `cmd/tools/testers` dials account, character and item over gRPC (since step 5, the admin API).
- **Infra:**
  - Compose runs the six services, postgres, migrate, nginx and testers.
  - The Dockerfile builds one image per binary.
  - `deploy.yml` has a matrix of seven images (the six services and migrate).
  - `deploy.sh` pulls everything, optionally stops everything, then brings it up. It has no order between services.
  - Step 5 moved the image, Compose, the deploy and Alloy onto `cmd/finga`.
- **Monitoring:**
  - Alloy has one scrape job, `finga`, with a `service` label per target.
  - There is one dashboard with 24 panels. Three of them group by `service`, and the logs panel lists the six names.
  - There are no alert rules.

## 4. Modules and facades

### Layout

- Each service directory becomes a module, and its root package the **facade**. Since the layers restructure, the facade is the module's package in the application layer, `internal/application/item/item.go` and so on, and its other code sits in the layer folders, a package per module in each (§12, the layers note). Before, the module was one folder, under `server/internal/modules/` from the rename after the 3D switch and under `server/modules/` from step 7.
  - Only the module's own layers and the wiring, `internal/dependencies`, import below its facade. depguard holds that; Go's `internal/` rule did while a module was one folder.
  - The per-service mains lived in `server/cmd/<service>`, since a directory holds one package, until step 6 deleted them.
- **The facade exports:**
  - `New(Deps) (*Module, error)`, which builds the module from its `host.Module` and adds its tasks and drains there, so there is no separate `Register` (world's still takes a ctx, and every other module's `Deps` carries its `Store`, built by the wiring: see the layers note);
  - methods mirroring today's RPCs;
  - `Subscribe` for a stream.
- **Its types are its contract.** The facade declares Go types for its requests, results and events, in place of the internal protos. Identifiers, errors and anything already shared stay in `internal/shared/kernel`.
  - The facade converts between them and the module's model, as the gRPC handler converts proto today, so the internals can change without changing the contract.
- **Errors are `kernel` values.** A model returns the kernel's rule as it is, with no table between them.
  - A `kernel.Rule` is a failure named by its contract reason, in `internal/shared/kernel/errors_<module>.go`. `kernel.Declare(code, name, status, message)` declares one with everything a client reads: the six-digit code, the name, the HTTP status and the message, and its reason is the name in snake case. A rule the client never meets, or one that answers a code others share, is `kernel.NewRule(reason, public)`. The reason is unique across modules, and `kernel.ReasonOf` reads it.
    - No retry passes a rule, but a retryable one, declared with `.Retryable()`: account's `busy`, and world's `map_busy` and `world_stopped`. It's `transient.ErrUnavailable` too, so a retry keyed on that retries it, and its reason still reaches the wire.
  - `pkg/transient.ErrUnavailable` stays the failure a later try may clear, and `kernel.ErrInternal` is a recovered panic.
  - `failure.PublicOf` reads the rule's own public, so every client-facing code is unchanged, and `testdata/errors/codes.json` is written from `kernel.Publics()`.
- **Dependency order:**
  1. account and item, which call nobody;
  2. character, which calls item;
  3. social;
  4. world, which calls character, item and social;
  5. account's connection flows, which call them all (the player-facing side was a `gateway` module until step c of the layout correction, and is account's now).

  The graph has no cycles, and the rule tests keep it so.

### Every facade call

A small helper in the facade wraps each method:

- **Span:** a trace span named `<module>.<Method>`, with a `module` attribute. It replaces the gRPC interceptor's span, so traces read as they do today.
- **Metrics:** `finga_module_calls_total{module,method,code}` and `finga_module_call_duration_seconds{module,method}`. They replace `grpc_server_*` and `grpc_client_*` on the dashboard.
- **Panics:** a panic is recovered, counted in `finga_panics_total{module}`, logged with its stack, and returned as `kernel.ErrInternal`. A bug in item fails that call, not the game.
- **Deadlines:** the caller's context carries the deadline, as it does now.

### Adapters

- Each consumer keeps its ports (`ports.go` of its use cases) and serves them with in-process adapters over the other modules' facades, in `internal/adapter/<module>` (`internal/local` until the layers restructure).
- During steps 2 to 5 the gRPC adapters in `internal/clients` existed beside them, and the composition root picked one. Step 6 deleted the gRPC ones.
- Application code barely changes, since it only ever saw the ports.

### Streams

- **A producer's facade has `Subscribe(id) *hub.Sub[Event]`** over a hub it owns, with the bounded queues the handlers had: world 8192, social 4096 for the nodes and 4096 for the worlds, sessions 1024. The events are the facade's own types, and a full subscriber is closed, as before.
- **A new `hub.Follow` replaces `grpcx.Follow` for in-process consumers,** in step 4 with its first consumer. It subscribes, pumps events to the handler, and on a close calls `OnBreak` so the consumer resyncs.
  - It resubscribes after a short backoff, doubling from 10 ms to 1 s with each wait jittered ±50%, since no network sits between them.
  - A panic in the handler breaks the subscription and is counted, as now.
- **`BootId` went in step 6.** One process has one boot, and a break always means a resync.
- **Kept and tested:** the publisher never blocks, a full subscriber is closed, and the consumer resubscribes and resyncs.

## 5. One host

- **One process, one host:**
  - one Prometheus registry;
  - one panic counter, labelled by module;
  - the Go and process collectors once;
  - one tracer provider (`service.name` is `finga`), with `otel.SetErrorHandler` called once;
  - one logger, each module's carrying `module`.
- **Listeners:**
  - public HTTP (REST and `/ws`) on 8080;
  - ops (health, readiness and `/metrics`) on 9100;
  - and, in dev and CI only, the admin API (section 8).
- **The host's gRPC server, health service and `Dial` went in step 6.** The container's healthcheck probes readiness on the ops port.
- **Database:**
  - One pgx pool for the modules that have tables (account, character and item), from `host.Database` once.
  - Transaction metrics carry the module whose store ran the transaction, and the facade call it served as `operation` (`other` outside a call): `finga_db_tx_duration_seconds{module,operation}` and `finga_db_tx_retries_total{module,operation}`. The call's method travels in its context, so a call made inside another module's call is named by its own method.
- **Game data loads once,** and the modules that need it share the read-only copy.

### Draining on SIGTERM

1. Readiness goes off.
2. The server stops accepting, sends every player `Kicked{server_restart}`, and closes the sockets.
3. World flushes its checkpoints and its pending item batches.
4. Every module's tasks stop.
5. The database pool closes, then the tracer flushes.

A second signal kills at once, as now. The whole drain runs within `shutdown_grace`.

### When a goroutine fails

Today a panicked map stops `World.Run` and only the world process restarts; a failed item or social task restarts only that service. In one process the host decides, by what the goroutine owns:

- **A call** (a facade method): recovered and returned as `kernel.ErrInternal` (section 4).
- **A connection or a request:**
  - the transport's per-player command or action goroutine closes that player's socket, so they reconnect;
  - an HTTP handler answers 500.
  - The game goes on for everyone else.
- **A restartable task,** a loop that keeps no live game state of its own:
  - Examples:
    - item's outbox and retention;
    - account's session watch and retention;
    - social's sweeps and retention;
    - the account's stream pumps;
    - world's party copy.
  - The host restarts it with backoff, 100 ms to 5 s.
  - It counts `finga_task_restarts_total{module,task}` and logs the panic with its stack.
  - Streams resync through `OnBreak`, as after any break.
- **A vital task,** one that owns live game state: world's map tick loops, its persistence loop, and its `itemcalls` workers, which hold players' pending items.
  - A failure drains the process as on SIGTERM. The other maps flush their checkpoints and pending batches, and players are kicked with `server_restart`.
  - Then the process exits non-zero, and Compose's restart policy starts it again.
  - That's what a world restart does today, except that the sockets close too and players reconnect.
- **Each task says which it is** when it's registered (`h.Task(name, run, host.Restartable)` or `host.Vital`). There's no default, so every new task chooses.

## 6. Config

One file, strict as now. Its shared sections are followed by one section per module:

```yaml
http: {addr: ":8080", cors_origins: [...], account_limit: {per_second, burst}}
ops: {addr: ":9100"}
admin: {addr: "127.0.0.1:9200", enabled: false}
shutdown_grace: ...
log: {...}
tracing: {otlp_endpoint: ...}
database: {url: ...}
data_dir: data
ws: {hello_timeout, command_queue}
account: {..., connections: {join_timeout, check_interval}}
character: {...}
item: {...}
world: {...}
social: {...}
```

- **Overrides** stay `FINGA_<PATH>`, now including the module, as in `FINGA_WORLD_<KEY>`.
- **Dropped:** `grpc.listen` and `dependencies.*`.

## 7. Monitoring

- **Metric names keep their `finga_*` names.**
- **The scrape's `service` label becomes `service="finga"` on one target.** A new `module` label sits on the metrics that are shared across modules: panics, database transactions, retention, outbox, and module calls.
- **Dashboard:**
  - The three panels that grouped by `service` group by `module`.
  - The gRPC panels become module-call panels.
  - The logs panel selects `{service="finga"}` and splits by the `module` attribute.
- **There are no alert rules to move.**
- **`cmd/tools/bot`'s metric flags** default to 9100.

## 8. Tools

- **`cmd/migrate` stays.** It already applies the three sets under one lock, each with its own goose table. Since the layers restructure, they are one sequence with one table (§12).
- **`cmd/tools/testers` uses a private admin API:**
  - HTTP on its own address, off by default.
  - Dev Compose and CI turn it on. Prod never does. #67 kept testers off prod only by pinning its target to `production.invalid` in the overlay; the admin API gets a pin and a check:
    - the prod overlay pins `admin.enabled` to false;
    - CI renders the prod Compose config and fails if the admin API is on.
    - It writes as a session's account and grants items, so it must never reach prod.
  - It listens on its own address, never the public or ops listener, so neither nginx nor a scrape can reach it.
  - Its endpoints are the calls testers makes today (sessions, characters, inventory and item grants), written through the modules' facades. The item and idempotency rules therefore hold.
  - Testers keeps driving the server for the rest.
- **`cmd/tools/bot` doesn't change,** beyond the metrics port.

## 9. Infra and CI

- **Image:** one `finga` image from `cmd/finga`, plus the `migrate` image. The Dockerfile's `SERVICE` argument goes.
- **Compose, dev and prod:** one `finga` service (public 8080, ops 9100, and admin in dev) in place of six. nginx routes to it. Monitoring scrapes it.
- **`deploy.yml`:** the image matrix is `[finga, migrate]`.
- **`deploy.sh`:** pulls, stops if asked, starts one service, then runs the same health and URL checks.
- **Makefile:**
  - `run` starts one process.
  - `test-service` goes, and `make test` covers everything.
  - `breaking` runs on the client contract only, since step 6.
  - Every other target keeps its name.
- **CI:**
  - The per-service matrix goes.
  - The generated-code check covers only the client protos once the internal ones are gone.
  - Lint, `cover-go` (80%), the web job, the Compose job (smoke, testers and edge) and the session-link check stay.

## 10. Tests

- **End to end:** `newStack` builds `cmd/finga`'s app in the test process (since #174, `internal/dependencies`, on the harness in `server/test/e2etest`), with real Postgres from `pgtest`. A service restart in a test becomes a whole-app restart.
- **Process tests:** they build the `finga` binary.
  - A `kill -9` and restart brings players back by reconnecting, from the last checkpoint.
  - An item failure during world's batches is tested by fault injection: a test-built item facade that fails a set number of calls. It's assembled in the test's composition, not as test-only API.
- **Rule tests** (`test/rules`):
  - **layers:** unchanged inside a module.
  - **`TestNoServiceReachesAnother` becomes `TestModulesMeetAtFacades`:** a module imports another only at its root package, never its `internal/`, and the dependency graph has no cycles.
  - **contracts:** goes, with the internal protos.
  - **model errors:** a model package declares no exported error, as its failures are the kernel's rules (derived from `internal/model/*`).
  - **no unrecovered goroutine:** a `go` statement appears only in `pkg/panics` and `pkg/runner`, and every other goroutine a binary starts is a reviewed site (section 2).
  - **ctx names, stamping, timestamps and docs:** unchanged.
  - **copy rows** (since large regions step 6b): every map event, world stream event and push has a row in its conversion's copy test.
- **Unit tests** move with their code. Each facade gets table-driven tests of its conversion.

## 11. When things fail

| Failure | What happens | Why it is safe |
| --- | --- | --- |
| A module panics during a call | That call fails with an internal error; the panic is counted and logged | The facade recovers it, as the gRPC server did |
| A stream consumer falls behind | Its subscription is closed; it resubscribes and resyncs | The hub never blocks the publisher, as now |
| The process crashes | Every player is disconnected and reconnects; world restarts from its last checkpoints | The client already reconnects after a restart; checkpoints are as frequent as now |
| A deploy | Every player gets `Kicked{server_restart}`, then reconnects | The drain kicks players before world flushes |
| Postgres is down | Logins and item writes fail; the world keeps ticking and retries its saves | Unchanged: the tick never waits on the database |
| A restartable task panics | It restarts within 5 s; a stream it fed resyncs | The host restarts it with backoff and counts it |
| A vital task panics: a map's tick, world's persistence, or an `itemcalls` worker | Every player is kicked with `server_restart` and reconnects to a fresh process | The process drains, flushing what it can, and exits; Compose restarts it from checkpoints, as a world restart does today |
| A connection's goroutine panics | That player's socket closes and they reconnect | It's recovered per connection; nobody else notices |

## 12. Build order

Seven PRs, each green on `make test`, `make lint`, `make cover`, `make breaking` and the Compose job, with their docs in the same PR:

1. **One host for many modules:**
   - a shared registry and `module` labels, one panic counter, and database metrics per pool;
   - the merged config;
   - game data loaded once;
   - restartable and vital tasks, the three bare `go` statements moved under the runner, and the rule test banning them.

   Every service still runs alone as today.

   As built:
   - `host.Start` builds the process's host from the merged config, and each binary's `Build` adds its module with `h.Module(name)`: its logger carries `module`, and its panics, tasks and transactions are counted under its name.
   - One file, `server/config/config.yaml`: the shared sections, then a section per module. Until step 6, a module's section also holds its process keys (`ops`, `grpc`, `dependencies`), so an override names the module, as in `FINGA_WORLD_DEPENDENCIES_ITEM`. The top-level `ops` comes with `cmd/finga`.
   - The shared families (panics, transactions, retention, the outbox gauge and task restarts) register once per registry, or join the family already there.
   - Tasks are restartable or vital as section 5 lists them. World runs as three vital tasks: the map loops (`world`), `saves`, and `item calls`.
     - `saves` retries a failed save until the maps have stopped. Then it retries each checkpoint left until it lands, within `flush_timeout`, which follows `shutdown_grace` as before.
     - A vital task's failure drains the process as SIGTERM does. So when `item calls` fails, the maps keep ticking through the drain window, until the tasks are stopped.
     - Social's sweeps run on timers, not as a task, each under the module's recorder.
   - The rule test covers every way to start a goroutine (section 2), called or taken as a function value, in a function or a package-level initialiser. The reviewed sites recover on their own goroutine: the wsconn reader, writer, pinger and last flush close the socket with 1011, and the gateway's command and action goroutines close their player's socket.
2. **Facades for account, item, social and character,** with the call helper (span, metrics and panic recovery). Each gRPC handler becomes a thin layer over its facade.

   As built:
   - The six mains moved to `server/cmd/<service>`. The goroutine rule names the six game binaries and fails on any other binary in `cmd/` that isn't a listed tool (bot, migrate, testers).
   - `internal/facade` is the call helper, from `host.Module.Calls(errors)`. A method starts with `ctx, call := m.calls.Start(ctx, "Name")` and defers `call.End(&err)`.
     - The span is `<module>.<Method>`, with a `module` attribute.
     - The metrics are `finga_module_calls_total{module,method,code}` and `finga_module_call_duration_seconds{module,method}`, shared families. The code is `ok`, the rule's reason, `unavailable`, `canceled` (the caller gave up) or `internal`, and nothing else.
     - A panic is recorded by the module's recorder under the flow `call` and returns `kernel.ErrInternal`.
   - `ErrUnknownClass` became a rule. `ErrBadID` stays `typedid.ErrMalformed`, so an ID decoded from JSON still matches it, and `ReasonOf` reads it as `bad_id`.
   - Each handler converts proto to and from its facade's types. Its table maps kernel errors to the same codes and reasons as before, so the wire is unchanged. A reasonless `codes.Internal` row answers with the text a recovered panic always has.
   - Item's facade checks idempotency keys, the cause of an Add, and an AddMany's size, refusing a malformed drop alone, so callers in the same process meet the same rules. The handler keeps its checks in their old order.
   - Account's and social's notifiers, the handlers' streams, were a `Deps` field until step 3 brought `Subscribe`. Character takes item's starter grant the same way until step 4.
   - Rule tests:
     - every model error has a row in its facade's table, and each of the module's kernel rules and contract reasons one in its handler's;
     - every `NewRule` call is in kernel, with a constant snake-case reason that no other rule and no call code takes;
     - the gateway's `PublicOf` covers kernel's shared errors, and the module rules get rows in step 4, when the gateway first calls a facade.
   - `kernel.IsRule` comes with its first caller in step 4. Each caller's retry predicate carries over unchanged there: `!IsRule` for character's starter grant and world's loot, transient for world's saves and social calls.
3. **World's facade, and `Subscribe` on every producer.**

   As built:
   - `services/world` is the world's facade. `New` builds the maps, the party copy, the announcements and the item-call pool, with their tasks, from `Deps{Module, Config, Data, ID, Remote}`. `Remote` holds the character, item and social gRPC clients until step 4 hands it their facades. It refuses a tick rate that splits a movement step or outlasts an action, as `app.Build` did.
   - Its 18 methods mirror the RPCs, each for a `Presence` (character and connection). `Join` takes the gateway too, and answers `kernel.ErrNotSubscribed` while the gateway's stream is closed. The handler still checks that first, so a Join malformed as well names the same fault as before.
   - The world declares its own events and views: a sealed `Event` of the 20 a map sends a player, plus `Frame`, each in a `Delivery{Character, Conn, Tick, Event}`.
     - The facade's sink converts on the map's tick and copies what the tick goes on changing: quest counts and skill points.
     - The handler converts to `world.v1` on the stream's goroutine.
     - A test fills every field of each model event with a distinct value and checks the facade's event holds them all, and has no field the model can't fill.
   - The extra copy of a frame costs 3.5 to 4.3% in time and about 20% in bytes per frame (`BenchmarkAMapsFrameIntoTheFacade` plus the handler's `BenchmarkAFrameOnTheWorldStream`, against step 2's single bench).
   - Account's sessions, social's deliveries and memberships, and world's deliveries each come from the producer's facade, as `Subscribe`. The notifiers left `Deps`.
   - Social's sweep of a gone gateway, and the lock that keeps it from undoing a newer registration, moved into the facade as `GatewayLeft`. The handler calls it when a gateway's stream ends.
     - The sweep calls the party application directly, so a panic there is recorded once, under `job`, and ends the sweep.
     - Its sweep Offlines aren't facade calls, as retention's work isn't.
   - `kernel/errors_world.go` holds the world's 30 rules. Its `ErrClassUnavailable` and `ErrNotUsable` are the character's and item's. `map_busy` and `world_stopped` answer Unavailable with the reasons they always had.
   - `BootId` stays on the gRPC streams until step 6. One process has one boot.
   - Each module's `wire_test.go`, world's included, pins every error the module meets to the code and reason it had before step 2. It runs through the host's `Calls` and the handler's table.
4. **`cmd/finga` and the in-process adapters:**
   - one composition root;
   - `hub.Follow`, for the world's party copy and the gateway's streams;
   - the end-to-end stack and the process tests on it;
   - fault injection for item.

   The six binaries still build.

   As built:
   - `cmd/finga/app.Build` is the one composition root (as built in #174, `internal/dependencies.Build`, a file per module). It builds account, item, character, social and world in the order they call each other, then the gateway over them, on one host from `Config.Host("finga")`: the shared sections and the new top-level `ops` (9100), with no gRPC server. The six binaries still build, and Compose still runs them.
   - Each consumer's in-process adapters are in `internal/local`, beside `internal/clients`:
     - character's starter grant;
     - world's loads, saves, loot, equipment, starter grant and party copy;
     - every gateway port.
   - A module's `Deps` take the others over gRPC or in process, never both: character's `Starter` or `Item`, world's `Remote` or `Local`, whole. The gateway's `app.Build` dials as before, and `app.BuildLocal` takes the facades.
   - `hub.Follow` follows a hub subscription:
     - `subscribe` opens one, then `sync` hands over what comes first: the party table, `WorldSubscribed` or `SocialSubscribed`. The subscription is held before the hand-over, so a failure or a panic there closes it at once;
     - after a break it calls `OnBreak` and resubscribes after a wait doubling from 10 ms to 1 s, each ±50%, reset once a subscription held past 1 s;
     - a panic in `sync` or in handling an event breaks the subscription and is recorded under the flow `stream`.

     World's party copy and the gateway's three streams follow with it in process.
   - On a break of its social stream, the gateway's adapter calls `GatewayLeft`, as the handler did when a stream ended. It subscribes again within the grace and registers its players again, so the sweep finds it back and every party stays.
   - Errors reach the gateway as the kernel errors themselves:
     - `PublicOf` has a row for every kernel error, the Public errmap gave its reason, and reads a transient failure as Unavailable;
     - the adapters' kind is `ErrNotSubscribed` for `kernel.ErrNotSubscribed`, and `ErrUnavailable` for anything that is `transient.ErrUnavailable`, the retryable rules included;
     - the world adapter names world's `class_unavailable` Internal, as errmap read world's reason: a class the data lacks is the server's fault. Character's Create still answers `CLASS_UNAVAILABLE`.
     - A rule test reads each handler's table and errmap, and checks every row reaches the client as it did over gRPC.
     - Account's `busy` now carries the kind `ErrUnavailable`, where gRPC's ResourceExhausted carried none. The gateway reads the kind only of world calls.
   - `kernel.IsRule` came with its first callers. The retry predicates carried over unchanged:
     - `!IsRule` for character's starter grant and world's loot;
     - for world's saves and social calls, transient: `transient.ErrUnavailable`, a deadline or a cancel;
     - a save is refused by `IsRule`.

     Table tests pair each failure in process with the status it replaces. Two pairs differ, for failures none of these calls meets:
     - a retryable rule, which item and character never answer, is retried by loot and the starter grant and doesn't refuse a save, where its reason was final over gRPC;
     - a rate limit or a session race, Aborted or ResourceExhausted over gRPC and transient there, is a rule in process. Only a login or a chat line answers one, and the world calls neither.
   - World's `Join` answers its tick rate in the `View`, which the gRPC handler took from its config.
   - A frame's removed lists and an item's roll cross between modules as copies, as they did through the wire, so no module shares another's buffers.
   - The gateway waits for the world's answer to a join, which the world gives within its own timeout past the caller's deadline. Over gRPC it gave up at `join_timeout`.
   - `database.max_conns` (20) sizes one pool per process. The three services with tables had 60 between them, and `cmd/finga` has 20 for all three. Step 5 raises it once the six binaries no longer share the key, within Postgres's 100.
   - Only a module's `internal/local` and `app` may import another module, and only its root package (depguard). A rule test keeps item and character from declaring a retryable rule, which would part the predicates above from what they did over gRPC.
   - Tests:
     - `newStack` builds `cmd/finga`'s app on fixed loopback addresses. A restart row restarts the whole game, which kicks every player with `server_restart`, and the players reconnect with their sessions.
     - Rows that call item directly use its facade on a host never run, over the same database.
     - The process tests build the `finga` binary: a SIGTERM saves the players, and a `kill -9` during pickups loses and duplicates nothing.
     - `TestGrantsTheItemModuleFailsLandOnceEach` composes the game in the test, the world granting through an item facade that fails three calls before they commit and three after.
     - `TestModulesMeetAtFacades` replaced `TestNoServiceReachesAnother`, the layers rule counts `local` among the adapters, and the goroutine rule covers `cmd/finga`.
5. **Infra:**
   - the image and Compose, dev and prod;
   - `deploy.yml` and `deploy.sh`;
   - Alloy and the dashboard;
   - the Makefile and CI;
   - the admin API, with testers moved onto it, pinned off in the prod overlay and checked in CI;
   - the bot's port.

   Smoke, bots and testers pass.

   As built:
   - **Image:** `server/Dockerfile` has a stage per image: `finga` (the default), `migrate` and `testers`. One build stage compiles the three binaries, and each image holds its binary and its config file; `migrate`'s holds no game data. The `SERVICE` argument is gone. `deploy.yml` builds the stages `finga` and `migrate` (`build-image.yml` takes a `target`), and the prod Terraform's ECR repositories are `finga`, `migrate` and `web`.
   - **Compose:** one `finga` service in place of six. It publishes 8080 and 9100 on 127.0.0.1, with a stop grace of 25 s (`shutdown_grace`, world's `flush_timeout`, the trace flush and a margin), which a test in the host package checks against the config and its trace flush. nginx passes to `finga:8080`. `FINGA_GATEWAY_OPS_PORT` became `FINGA_OPS_PORT`, and the item and world ops ports went. `deploy.sh` needed no change: it starts what Compose lists.
   - **The admin API** (`internal/adminapi`, served by `cmd/finga/admin`; as built in #174, `internal/shared/adminapi` and `internal/handler/admin`):
     - `admin.addr` (127.0.0.1:9200) and `admin.enabled` (false). `app.Build` serves it, after the gateway, only when enabled.
     - Every request carries a player's session as a bearer token. The API validates it with account, then loads the path's character as that account's, so it acts on the session's own characters only; another account's is not found.
     - Its endpoints read a character's progress and set it as the world's checkpoint saves it (in a place, at a level, with the points unspent), list its items, and grant one as a drop under the caller's key. Each goes through the modules' facades, so the item and idempotency rules hold.
     - Progress is checked against the game data first: a known class and map, a level up to the cap, HP and energy within the level's maximums, and known quests with a count per objective.
     - It is written only while the character is offline, through the world's `Offline`: that runs the write under the character's lock, and only if no map holds the character and no save of it is pending or under way, so no join or later save undoes it. Otherwise it answers 409 `character_online`, and testers waits until the session its login kicked has been saved.
     - A rule answers 422 with its reason (`bad_progress` with what is wrong), a bad session 401, another account's character 404, and a bad body or ID 400.
     - Dev Compose turns it on inside the network only (`finga:9200`, published nowhere), and `make run` on loopback. While it is on, any player session on that stack can grant itself items and levels.
     - The prod overlay pins `FINGA_ADMIN_ENABLED` to false. `make prod-check` (`infra/deploy/prod-check.sh`, in CI's Compose job) renders production's Compose config from `prod.env`, as `deploy.sh` does, and fails if the pin is missing, finga is on the host network, `CONFIG_PATH` or a mount replaces its config, or any service publishes 9200.
     - `cmd/tools/testers` signs up, logs in, creates and plays through the gateway as before, and writes progress and items through the admin API with its session.
   - The character module refuses a checkpoint or level-up with a number its columns can't hold (`bad_checkpoint`): a level below 1, a negative count, exp or HP, energy past a smallint, or a position that isn't a finite float32.
   - `database.max_conns` is 60, the 20 each the three services with tables had; `cmd/finga` is its only user. Compose sets Postgres's `max_connections` to 100 beside it.
   - **Monitoring:**
     - Alloy scrapes one target, `finga:9100`, as `service="finga"`, and labels the logs by `level` and `module`. `make up OBS=1` recreates Alloy, as Compose sees no change inside its one bind-mounted config file.
     - The dashboard's Services row became Modules: module calls per second, the failed ones by module and code, and p99 by method, from `finga_module_calls_total` and `finga_module_call_duration_seconds`.
     - The four caller-to-service panels went, with no counterpart in process. Transactions and panics group by module, kept traces by span name, and the logs panel selects `{service="finga"}`.
     - A transaction is labelled with the facade call it served (#106): in process there is no gRPC method to name it by.
   - **Bot:** one `-metrics` address, the game's ops (9100). It scrapes only that page, which has every metric; its two old flags on one binary counted every tick twice.
   - **Makefile and CI:** `make run` runs the one binary; `test-service` and CI's per-service matrix went; CI's Compose job runs `make prod-check`.
   - Tests:
     - `TestTheAdminAPI` covers progress, progress the game data refuses, items, a grant made once under its key, a rule's refusal, and a character on a map, then saved once it left. On every route it covers another account's character, no session, a forged token, a session logged out or expired, and a bad ID or key.
     - `TestTheAdminAPIIsOffUnlessEnabled` checks nothing listens when it's off. The e2e stack turns the admin API on, as dev does.
     - `TestOfflineWaitsOutTheLastSave` checks the world runs nothing while the character is on a map or its last save is pending, and that a join waits for the write.
6. **Delete gRPC:**
   - the internal protos and their generated code;
   - the handlers, gRPC clients and error maps;
   - the per-service mains, configs and apps;
   - the host's gRPC server, health service and `Dial`;
   - `runner.GRPC`, and `pkg/grpcx` (its `Follow` moved to `hub.Follow` in step 4).

   The rule tests change as in section 10, and the root README and infra READMEs are updated.

   As built, in two PRs:
   - **6a (#110)** moved the suites that ran through gRPC first, while it still existed. World's facade suite drives `*world.Module`. The gateway's REST and WebSocket suites run the production `internal/local` adapters over in-memory fakes of the module interfaces, with the streams on hubs the fakes own. The PR compared coverage per package before and after, and named each assertion only the gRPC layer could make.
   - **6b (#111)** deleted:
     - the internal protos (`api/proto/internal`) and their generated code, and `protoc-gen-go-grpc` from `buf.gen.yaml` and the module's tools;
     - every module's gRPC `internal/handler` (the gateway's REST and WebSocket handler stays) and `internal/clients`, with the gateway's `errmap`;
     - `cmd/{account,character,item,social,world,gateway}`, and the `app/` of account, character, item, social and world;
     - the host's `ServeGRPC`, `Dial`, health service and gRPC client metrics; `runner.GRPC`; `panics.FlowGRPC`; `pkg/grpcx`; `internal/itemroll`;
     - `BootId`: the gateway's `SocialSubscribed` carries nothing, and its branch that cleared every party when social's boot changed went;
     - what only the gRPC code called: world's `Module.Subscribed`, item's `CheckKey`, `kernel.ParseAccountID` and `ParseSessionID`, and `tracing.Propagator`;
     - the error code `PARTY_CHAT_UNAVAILABLE` (440016), which only `errmap` reached, from a reason social never sent. Its number stays retired.
   - The gateway's `app.Build` takes the modules, in `BuildLocal`'s place. World's `Deps` take `Character`, `Item` and `Social`, and character's `Item`, with no gRPC alternative.
   - **Config:** the modules' sections lost `ops`, `grpc` and `dependencies`, and character's section, left empty, went. `Config.Host` knows only `finga`.
   - **Pinned in process, as literals:**
     - each module's `errortable_test.go`: every model error to its kernel error, its reason and whether a retry keyed on `transient.ErrUnavailable` retries it, where `wire_test.go` pinned the gRPC code and reason;
     - the gateway's `local/public_test.go`: every kernel error to the `Public` name a client sees and the kind the use cases act on, with a row per kernel error kept by the error-table rule. `local_test.go` keeps world's `class_unavailable` internal;
     - world's `local/predicates_test.go` and character's `local/local_test.go`: each retry predicate's answer to a module's own failure, a transient one, a retryable rule, a final rule, a bad ID, a deadline, a cancel, a rate limit and a session race.
   - **Checks only a deleted test made**, with the code they guarded still there, were written again in process: `hub.Follow`'s backoff reset and its close when its context ends; `cmd/finga`'s app pruning each store from its start, and showing each map's tick and every save-drop reason at 0; `world.New`'s tick-rate checks; and a mob's pose, an HP-only change's unset sheet, a Snapshot's absent boss and each promotion condition's kind through the world facade and the gateway's adapter.
   - **Rule tests:** `contracts` went. The error-table rule checks the facades' tables, `PublicOf` and the gateway's pin. The goroutine rule covers `cmd/finga` alone. depguard denies `google.golang.org/grpc` everywhere; it stays in the module only as the OTLP exporter's transport.
   - World's `built` log line, with its map, class and mob counts, moved into `cmd/finga/app` (as built in #174, `internal/dependencies/world.go`).
7. **Rename `services/` to `modules/`:** mechanical, at a moment with no feature branch open.

   As built (#112): `git mv server/services server/modules` in one commit that changes nothing else. Every path that named it follows: the import paths (with gofmt re-sorting the imports they move), depguard's globs and package lists, the Makefile's package patterns, sqlc's paths, the rule tests' paths, and the paths in the docs. Section 3 and the notes of steps 1 to 6 keep `services/`, as they describe the code at the time.

   As built in the rename after the 3D switch: the shared code moved from `server/internal` to `server/internal/shared`, and the modules from `server/modules` to `server/internal/modules`, in one commit that changes nothing else. `server/internal` had meant the code the modules share, beside `server/modules`; now it holds both, each named for what it is. Go's `internal/` rule lets only code under `server/` import either, as before. Every path that named them follows: the import paths, depguard's globs, rewritten by meaning since `**/internal/**` would now match every module, the Makefile's and CI's package patterns, sqlc's paths, the tests' relative paths, and the paths in the README and these pages. §3 and the steps' notes keep the paths of their time.

   As built in the layers restructure (#174), 2026-11-16, the user's call: the server's code gathers by layer, each layer split by module, in place of a folder per module.
   - **The modules:** each is a package of the application layer, `internal/application/<module>`, its root the facade as before: `Module`, the contract, errors and events. Its use cases were its subpackages: `service` for account, character, item, pvp and social, which the correction below moved into the roots; world's as they were (`instance`, `mobs`, `loot`, `world` and the rest); the gateway's at its root, with `push`, `send` and `session`, as it has no facade.
   - **The other layers:** `internal/model/<module>`, `internal/repository/<module>` with sqlc's output, `internal/handler/<module>` over `internal/handler/transport`, `internal/metrics/<module>`, and `internal/adapter/<module>`, the in-process adapters `internal/local` held. A package is named for its folder, and code imports a module's layer package by the layer's name (`model`, `repository`, `adapter`), so it reads as it did.
   - **The wiring:** `internal/dependencies`, the one package that imports every layer of every module. A file per area (account, item, character, social, world, gateway, admin) builds its part, and `dependencies.go` assembles them. It replaces `cmd/finga/app` and the gateway's `app`; `cmd/finga` keeps only its main. The admin API's handler moved from `cmd/finga/admin` to `internal/handler/admin`.
   - **Config:** the modules' sections are files of the one package `server/config`, their types `Account`, `Gateway`, `Item`, `Social` and `World`, with `AccountSessions` and `GatewaySessions`.
   - **Migrations:** one goose sequence for every module, in `internal/migration`, versioned in `goose_db_version`. A database from before it doesn't upgrade; it starts empty, with no compatibility code. sqlc still gives each module's queries only that module's files, so no query reads another module's tables, and a test holds sqlc's lists to the files.
   - **Use cases in the root, no `service/` package (the user's call, 2026-11-27).** Account, character, item, pvp and social keep their use cases in the module's root package, beside the facade; `password` stays a subpackage of account, as a unit of its own. World's subpackages are its domains and stay.
     - **The facade no longer builds its storage.** A repository implements the use cases' ports, so it imports the root, and a root that also imported the repository would be a cycle. So each module's `Deps` carries its `Store` (social's `PartyStore`; item's `Store` also prunes its outbox and idempotency keys, so no facade takes a pool), built by the wiring on the host's database, and `New` no longer takes a ctx or opens the pool.
     - **The use cases are not a layer of their own.** The holder of a module's use cases is unexported (`cases`, `casesDeps` and `newCases`; social's are `partyCases` and `chatCases`), so a module's API is its `Module` and what the contract declares. Its files are named for what they do: account's `sessions.go`, character's `characters.go`, item's `grants.go`, `handin.go` and `wardrobe.go`, pvp's `queue.go`, `builds.go` and `deliveries.go`, social's `chat.go` and `party.go`.
     - **Names:** the use cases' types that shared a name with the contract's were renamed on the use-case side (item's `Changes`, `DropOutcome`, `DropBatch`, `QuestCompletion` and `RewardLine`); pvp's use-case types are the contract's own, declared once.
     - **The use cases' tests on Postgres** moved from `internal/repository/<module>` to the module's root, as external tests named `*_pg_test.go`, which reach the unexported holder through the module's `export_test.go`. `internal/repository/dbtest` is the database they and the repository's tests share: a template migrated with the whole sequence, started when the first test asks.
     - **Social's internal tests:** the repository imports the package, so they can't import the repository; `main_test.go`'s `TestMain` hands them the in-memory party store.
   - **Handlers by module (the user's call, 2026-11-27).** `handler/gateway` is gone. `internal/handler/transport` is what the handlers share: the HTTP engine and its edge middleware (trace, request log, CORS, login check, the per-account bucket), the WebSocket server, its inbox (the read loop, the rate limits, the command and action queues) and its outbox, and the two registries below. Each of `handler/{account,character,item,pvp,social,world}` holds its own part of both transports: a file's prefix names its protocol: **`ws_receive*.go` is client to server** (the WebSocket messages) and **`ws_push*.go` is server to client** (the encoders of the pushes the module owns), while the HTTP routes, their bodies and the admin routes are `http_*.go`. Receive and push exist only under `ws_`, since only the WebSocket's two directions are separate: an HTTP route takes a request and answers in the same call. There is no handler for the admin API of its own: its bearer check is the transport's (`transport.Admin`, which the wiring builds only where the admin switch is on) and each route sits in the lowest module whose application graph covers what it calls, in a `http_admin.go` file: the character's progress, its items and a grant in `handler/character`, which calls the character's use cases and the item's; the write of its progress in `handler/world`, which also calls the world, which must not hold the character while it is written.
     - **Registered, never imported.** A module's `WSRoutes` gives the transport its messages (`transport.Handle`, each with its chain of limit, queue and trace steps), its `RESTRoutes` its REST routes, and its `Encoders` the encoder of each push it owns (`transport.Encode`) and its section of the Welcome. The wiring calls them all; the transport imports no module's handler, and no handler imports another's. A second route for a message or a second encoder for a push is an error at startup, a push with no encoder is dropped, counted (`ws_unencoded_pushes_total`) and logged, and `test/rules` reads the source: every `model.Push` has exactly one `transport.Encode` and every `ClientMessage` exactly one `Handle`.
     - **Why Hello is the account's** (the first message, which joins the player and answers with the Welcome); **Ping** stays in the transport, which answers it on the read loop before any module is reachable. The rate limits (`transport.LimitInventory` and the others) and the span names that keep a trace stay in the transport, as a message's group is a fact about the connection, not one module.
   - **The gateway moves into account (the user's call, 2026-11-27).** There is no gateway module: `application/gateway`'s root, `send`, `session` and `push` are files of `application/account` (`commands*.go`, `connections*.go`, `streams*.go`, `lobby*.go`), its `Registry` and `Session` are `Connections` and `Connection`, and `adapter/gateway` is `adapter/account`.
     - **Why the join and the registry are the account's.** A player's connection is the player's login, and the account is the one module the others never call, so the code that calls every other module's facade on a Hello (the join, the Welcome, the push routing) sits there without a module cycle: account calls character, item, pvp, social and world, and none calls back.
     - **Models and failures:** `model/gateway` is `model/account`, which already had the account, its settings and its principal. The lobby's `Account` is `Summary`, and its `AccountRevoked` event `SessionsRevoked`. The failures, their codes and `PublicOf` are `internal/shared/failure`, which imports no module.
     - **The REST routes call the module facades** (the user's call, 2026-11-27): there is no Lobby. Each module's `RESTRoutes` takes the narrow port it calls (account's `Revoke`, `RevokeAll`, `Settings` and the rest, character's `List`, `Create` and `SetSkillBar`, item's `Wardrobe`, pvp's `Profile`, `SetBuild` and `Leaderboard`), the transport's login check takes `Validate`, and the handlers turn the facades' types into the response bodies. A handler may import its own module's facade and no other module's.
     - **The client's messages call the module facades too.** `WSRoutes` takes the narrow port each handler calls (world's twenty-odd commands, item's four inventory ones, social's party ones, pvp's queue), and the handler turns the message into the facade's arguments. The pass-through send flows are gone. What stays in account is what spans modules: the join and Welcome, the connection registry, the push routing, the session check and the drain, and chat, which cleans a line in social and hands a map line to world. The match forfeit is the world handler's, as the world holds the matches. Errors reach the transport as the modules' own and are named by `failure.PublicOf`; a class the game data lacks is the world handler's internal failure.
     - **The world's events are encoded by the world's handler, from the facade's own types.** The adapter no longer copies a world event into the model: a frame becomes one `world.Framed` per recipient, all sharing the frame so a gateway encodes each part once, and every other event reaches its connection as it is, with two neutral marks on the delivery (`Starts` for a Snapshot, which may start the ticks again after a restart, and `MapID` for a teleport, which names the map the player is on from then). `handler/world` registers an encoder for each event by its type, the level-ups, stats, inventory, chat, match and quest events included, and `handler/character` keeps only the Welcome's character until the join is done. A timer's time left is read when the message is made, not when the adapter handled it. `test/rules` reads the source: every such event and every remaining model push has exactly one encoder.
     - **The other modules' pushes and the Welcome are the handlers' too.** The social and pvp deliveries reach their connection as the modules sent them, and `handler/social` and `handler/pvp` encode them by type; the model keeps nothing of a module's views or pushes. A Welcome is built section by section, each module's handler reading what its module sent, which the connection flows carry without reading: the world's handler writes the character, its skill timers and quests from the world's `View`, the item handler the inventory and what is worn, the pvp handler the matches missed while away, the account's the token, the clock, the map and the waypoints. `handler/character` is REST alone, and there is one sheet encoder, the world's. What the account's use cases know of a join is a neutral `Joined` (the player, the map, the tick rate, the join's sequence, the waypoints, and the world's view held as an opaque value).
     - **Metrics:** `players_online` and `social_registrations_waiting` are `internal/metrics/account`; the `ws_*` families are `internal/metrics/transport`.
   - **The odd packages:** `password` sits under `internal/application/account`, as its service calls it; `itemtest`, item's database checks, under `internal/repository/item`; `worldtest` under `internal/application/world`. The end-to-end harness became the test-support package `server/test/e2etest`, so the item fault test could move beside the wiring's unexported builders, as a test of `internal/dependencies`.
   - **The boundaries** Go's `internal/` rule kept are depguard's. A rule per module denies its packages below the facade to all but its own layers and the wiring. A module still meets another only at its facade, through its adapters. The wiring, the admin handler and the migrations are guarded from below.
   - **Checked by meaning:** each server file's verdict on each package it could import, before and after, mapped through the moves; the module dependency graph from `go list -deps`, the same 9 edges reaching the same packages; and planted imports, one per run.
   - test/rules' kernel rule had denied `finga/modules`, which matched nothing after the rename after the 3D switch. It now denies every layer, the wiring and the migrations.

## 13. Decisions

Agreed on 2026-11-13:

1. **Rename `services/` to `modules/`, last and alone.** Every import path changes, so it waits for a quiet moment.
2. **`cmd/tools/testers` uses a private admin API** that writes through the modules. It's on in dev and CI, off in prod, and on its own address, never the ops port.
3. **Starter items stay an idempotent call,** not one transaction. A transaction across modules would tie one module's store to another's tables.
4. **Metric names stay.** The `service` label becomes a `module` label on the shared metrics, and three panels and the logs panel change.
5. **Facades recover panics,** so one module's bug fails a call, not the game.
6. **Facades add a span and call metrics** in place of gRPC's, so traces and the dashboard keep their detail.

Settled in review on 2026-11-13:

7. **A failed goroutine fails what it owns:** a call, a connection, or a task. Restartable tasks restart with backoff. Vital ones (world's map loops, persistence and `itemcalls` workers) drain and exit the process. No bare `go`.
8. **The admin API is pinned off in prod,** and CI checks the rendered prod config.

Also kept from the brief:
- the idempotent starter-items call and world's safety net;
- world's party copy;
- the `itemcalls` pool.

## 14. Alternatives considered

- **Keeping six services:** see section 1.
- **Merging without facades,** with modules importing each other's packages directly: simpler at first, but the boundaries would erode and a later split would be a rewrite.
- **Facade types as aliases of each module's model types:** no conversion code, but every internal change would become a contract change.
- **Testers writing to Postgres directly:** it would skip the item rules and idempotency, and it's safe only while the characters are offline.
- **Keeping gRPC between modules inside one process:** it keeps the plumbing, the error maps, and the conversion costs for no isolation.
