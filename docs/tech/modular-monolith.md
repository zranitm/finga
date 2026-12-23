# One binary: a modular monolith

> **Status: as built.** The design of the one-process server: seven modules, each behind a facade, in one process. The earlier six-service, gRPC form is gone and is not described here.

## 1. Why

- **At this size the split costs more than it gives:**
  - It would isolate failures only for item and social, and only with degraded modes that don't exist.
  - A world restart loses its in-memory state whether or not the server keeps the socket.
  - The services already ship together: one SHA for every image, and mixed versions unsupported. Independent deploys go unused.
- **One process has** no network failures between modules, no RPC plumbing, and one deploy unit.
- **The module boundaries stay,** so a later split remains possible. Sharding the world across nodes is the one case where a separate connection tier pays off.

## 2. What has to hold

- **A module's internals stay private.** Another module reaches it only through its facade, and the rule tests enforce it.
- **The tick never waits on the database, and the read loop never blocks.** The `itemcalls` pool and its batching, world's party copy, and the transport's per-player command queue keep it so.
- **A bug in one module doesn't take the game down.** A panic is recovered where the work came in (a request, a command, a task, a job, a stream message), counted and logged with its stack, and fails that piece of work, not the game.
- **Every goroutine runs under `internal/startup/process` or `panics.Recorder.Go`, or recovers its own panic,** so no panic goes unrecovered. A rule test enforces it over every package the binaries link:
  - the `go` keyword appears only in `pkg/panics` and `internal/startup/process`;
  - every other call that starts a goroutine (`errgroup`'s and a `WaitGroup`'s `Go`, `context.AfterFunc`, `time.AfterFunc`) is a reviewed site, listed by function in the test. A new one has to be looked at before it joins the list.
- **Streams keep their rules:** bounded queues, a publisher that never blocks, and a full subscriber closed, then resubscribed and resynced.
- **What players see is the client protocol:** REST, `/ws`, and every error code, whatever the modules do inside.
- **One Postgres, one migration sequence, and no module reading another's tables.** Every module's migrations are in `internal/infra/migration`, versioned in one goose table; sqlc gives each module's queries only that module's files.

## 3. Modules and facades

The modules are account, character, economy, item, pvp, social and world. Each is a package of the application layer, `internal/application/<module>`, whose root is its **facade**. The server's code gathers by layer, each layer split by module:

- `internal/model/<module>`: the rules and state; beside them sit the packages every module builds on (`kernel`, `gamedata`, `progression`, `sim` and the map packages), which import no module;
- `internal/infra/repository/<module>`: the stores, with sqlc's output;
- `internal/handler/<module>`, over `internal/handler/transport` (its WebSocket and REST sides are `transport/ws` and `transport/rest`): the module's part of the REST routes and the WebSocket, what comes in and its responses;
- `internal/infra/push`: everything that goes to a connection. Its router is the address book of the connections and the one place a module's `Push` lands; it writes the client's messages to the connection's outbox, the sending side the transport makes when it accepts a socket. `internal/infra/push/message` builds them: the client's messages of the world's, social's, pvp's and item's events, the Welcome and the Kicked, with the item's view and roll the handlers' responses share (Pushes, below); it knows no connection and no queue;
- `internal/infra/metrics/<package>`: the Prometheus metrics of a package that reports (the world's, the players' and the transport's); the wiring builds them and hands each package its observer, and no application package imports them or the client library (`metrics-are-the-wirings`); a library's own metrics stay beside it in `pkg/` (`dbxprom`, `retentionprom`);
- `internal/adapter/<module>`: the in-process adapters that serve a module's ports with other modules' facades;
- `internal/application/online`, with `internal/model/players`: the players connected to this server, the one application package above the modules: the session across them, which the modules stay peers of. They hold the registry of their connections, which is the address book's only writer, the Hello's join, the Welcome's parts, kicks, the session check and the drain, and call the account, world, item, social and pvp modules directly, through the narrow interfaces they declare. They also declare the ports `internal/infra/push` implements, in `ports.go`: the address book (`Book`), the connection it registers (`Endpoint`) and its outgoing queue (`Queue`), and the Welcome's parts (`WelcomeParts`). The transport and the handlers call them; no other application package, model or adapter imports them, push imports them for those port types, and they import no handler, push or other layer of a module;
- `internal/startup/wiring`: the wiring, the one package that imports every layer of every module. A file per module builds it, in the order they call each other, and `wiring.go` assembles them in one process, and `cmd/finga` runs it.

The repository, migration, push and metrics packages sit under `internal/infra`: they implement the ports the application declares, or write to the database, the connections and Prometheus, and nothing in application or model imports them (`infra-below-application`; online, which writes to the connections through push, is the one exception).

Only a module's own layers and the wiring import below its facade; depguard holds that.

### The facade

- **It exports** `New(…) (*Module, error)`, which only builds: it takes the plain inputs it uses, in the order logger, panic recorder, observer and tracer where it has them (the world takes its observer, the one interface its maps, loot and saves report to, and the wiring builds it on the process's registry), then config section, game data, store and ports (`Ports` is a struct of the other modules it calls, as the interfaces it defines). No application package imports `internal/startup/process`, and depguard holds that (`jobs-are-the-managers`). It also exports the methods for what other modules and the transport ask of it, `Subscribe` for a stream, and a plain method for each job that runs on it (item's `ExpireDue`, social's `PruneMembers`, account's `PruneSessions`, world's `Run`, `Save`, `RunParties` and `RunItemCalls`, pvp's `Match` (one matcher step), `FollowParties`, `FollowResults` and `Record`). The timers, the follows and the worker limits are the jobs': pvp's matcher is `Match` each second, and each match result the world reports is stored with `Record` on its own goroutine, 16 at once.
- **Its types are its contract.** A facade declares its own Go type for a request, result or event where the contract differs from the model, and aliases the model's type where they match (item's `Item`, `Result`, `Slot`, `Wallet`, `Look`, `Enhanced` and `GoldCause`; world's events), so a change to an aliased type is a change to the contract. Identifiers, errors and anything already shared stay in `internal/model/kernel`. Where the facade converts, the copy tests pin the conversion: a rule test requires a row for every map event and every pvp and social delivery, in the test of the push package that makes its message.
- **The use cases sit in the module's root package, beside the facade:** account's, character's, economy's, item's, pvp's and social's are methods on its `Module`, which holds its store and what else it needs directly, with no layer between a call and its use case; item's sit one file for each part (`grants.go`, `shop.go`, `market.go`, `wardrobe.go`, `trade.go`, `enhance.go`, `handin.go`), and its result is the stored idempotent reply's own type (`Result` is `Changes`). A module's API is its `Module` and what its contract declares. The facade does not build its storage: each module's `New` takes its `Store`, built by the wiring on the process's database (item's also prunes its idempotency keys), because a repository implements the use cases' ports and imports the root. World's subpackages are its domains (`instance`, `mobs`, `loot` and the rest) and stay.
- **A store has one way to a transaction:** `Store.InTx(ctx, func(tx Tx) error)`, which the use case calls where several writes must land together; a repository never opens one itself. `Tx` is one flat interface in the module's ports, holding the writes and locked reads that run inside it, named by what they do (`LockAccount`, `InsertSession`, `CountCharactersLocked`); there is no unit of work and no accessor per table. A write that runs alone is a method of the `Store`, and where the same methods run both ways the `Store` embeds `Tx` (account's), so a lock method then compiles outside a transaction and holds for one statement. Every row a `Tx` writes gets the transaction's time, and a `Store` write stamps its own.
- **Errors are `kernel` values.** A model returns the kernel's rule as it is, with no table between them.
  - A `kernel.Rule` is a plain error in `internal/model/kernel/errors_<module>.go`: its text and nothing a transport knows. What a client reads of it is one row in its module's handler (`internal/handler/<module>/errors.go`): `transport.Declare(rule, code, name, message)` gives the six-digit code, the name and the message, and a reason, the name in snake case; `transport.Reuse(rule, reason, public)` is a rule the client never meets, or one that answers a code others share. The reason is unique across modules.
  - A retryable rule, declared with `.Retryable()`, is also `transient.ErrUnavailable`, so a retry keyed on that retries it, and its reason still reaches the wire: account's `busy`, and world's `map_busy` and `world_stopped`. Item and character declare none; a rule test keeps it so.
  - `pkg/transient.ErrUnavailable` is the failure a later try may clear, and `kernel.ErrInternal` is what a failure no rule names reads as.
  - The wiring builds one `transport.ErrorTable` from every handler's rows. It finds the first row on an error's chain, outermost first, so a retryable rule answers as itself and not as a generic unavailable; REST, the WebSocket and the admin API read it. `testdata/errors/codes.json` is written from `transport.Publics()`, and a rule test requires exactly one row for every kernel rule. The HTTP status is the REST side's alone: the generic failures' are fixed in `internal/handler/transport/rest/status.go`, each REST module lists its own non-409 ones next to its routes (`internal/handler/<module>/http_errors.go`, `rest.Status(rule, status)`), the wiring builds one `rest.StatusTable` from them, and any other failure a client caused answers 409; social and world declare none.
- **Dependency order:**
  1. account and item are built first, and call nobody at build time;
  2. character, which calls item;
  3. social;
  4. world, which calls character, item and social;
  5. pvp, which calls world, social, character and item;
  6. economy, which calls world and item, and sits above them as pvp does: neither calls it;
  7. the transport, over all of them.

  The players' connection flows (the join, the Welcome, the registry of live connections and the push routing) call every other module's facade through their adapters, and no module calls the players, so there is no cycle; the rule tests keep the graph acyclic.

### Tracing and metrics at the edges

The facade methods are plain methods; what a call to a module costs and how it ends is seen where it enters:

- **Spans:** each `/api` request and each WebSocket command but the hot actions (an input, an attack, an enter-portal) starts a trace of its own (`HTTP <method> <route>`, `ws.<Command>`; `ws.EntryPoint` and `rest.EntryPoint` are the checks the sampler asks); database queries and connection acquires are spans under it (`pkg/dbx/dbxotel`, over otelpgx). A query with no kept trace above it starts none.
- **Metrics:** `finga_http_requests_total{route,code}` and `finga_http_request_duration_seconds{route}` per REST route pattern, and `finga_ws_commands_total{command,code}` and `finga_ws_command_duration_seconds{command}` per command. The code is `OK`, the refusal's name or `INTERNAL`.
- **Operation:** the route or command names the context the module's calls run under, which the database's transaction metrics (`finga_db_tx_duration_seconds{module,operation}`) are labelled with.
- **Panics:** the request middleware, the WebSocket chain, the process's tasks and `panics.Recorder.Do` recover and count them under their flow. World's saves recover their own: a panic in the character module's save is a failed save, retried like any other.
- **Deadlines:** the caller's context carries the deadline.

### Adapters

A consumer keeps its ports with its use cases and serves them with adapters over the other modules' facades, in `internal/adapter/<module>` (players, character, economy, pvp and world have them; account, item and social are only called). An adapter reads a failure as the kernel's own: `transient.ErrUnavailable` is the kind a caller retries, a rule is final. The wiring builds each adapter and hands it to the module as the interface the module defines (`character.Ports.Starter`, `world.Ports`, pvp's `WorldFeed` and `SocialFeed`), so no application imports an adapter, and `dependencies` shows who adapts what to whom.

### The transport

`internal/handler/transport` is three packages. The package itself holds the failures every handler shares (the public codes, the error rows and their table). `transport/ws` is the WebSocket server and each socket's connection (the read loop, the rate limits, the command and action queues; a connection's outbox is in `internal/infra/push`), and `transport/rest` the HTTP engine and its edge middleware (trace, request log, login check, the per-account limit), the REST mount, the status table and the admin API. The two sides never import each other, and neither imports a module's handler; `transport/transporttest` is the tests' shared error table. Each `handler/<module>` holds its own routes and responses. A WebSocket message's path reads in the order it runs: the read loop looks up its route, charges its limit and queues it (Hello only first, Ping answered there), then it is dropped if the Hello failed, or runs the handler through its route's middleware stack (`ws.Server.Default`: measured, traced, timed; `ws.Server.Hot` for an input, an attack and an enter-portal: no trace; Hello's: no deadline) and is answered, outside the stack, exactly when the message carries a request ID, with an `ok`, the handler's own Response, or the refusal's code:

- in a module's handler, a file's prefix names its protocol: `ws*.go` is the WebSocket (its messages and routes in `ws.go`), `http_*.go` the REST routes, their bodies and the admin routes. The transport's own `ws` and `rest` packages serve one protocol each and carry no prefix (the connection, its read-loop side, is `transport/ws/connection.go`, and its outbox is in `internal/infra/push`);
- **registered, never imported:** a module's handler gives the transport its messages (`WSRoutes`, a `ws.Routes`) and its REST routes (`RESTRoutes`, a `rest.Routes`); each is optional. The wiring lists each module's routes to the WebSocket server and to the REST mount, in the same order; the transport imports no module's handler and no handler another's. A second route for a message is an error at startup, and a rule test reads the source: every client message has exactly one route;
- a handler calls its own module's facade through a narrow port, and turns the facade's types into the response; the push is not its work (Pushes, below).

Hello is the players': it joins the player and answers with the Welcome, which `message.Welcome` builds from the named parts the players gathered: the world's, the item's and pvp's. Ping stays in the transport. Chat is the social handler's: it cleans a line through the social module, which delivers a party line itself, and hands a map line to the world with the player's presence from the connection. A command's handler returns nothing or its own `Response`, and the chain answers only that: whatever else the server sends goes module event, the module's `Push` port, push's router, the connection's outbox, so a command's changes may reach the player before or after its answer, and the client applies them by revision.

### Pushes

What the server tells a player is an event the application raises, where the flow is: it names the event and who hears it. The flow is easy to trace from the raise to the audience, and no interface stands between.

- **Each module raises plain values of its own:** the world's maps raise the model's events (`model/world`), pvp's, social's and item's pushes tell `pvp.Delivery`, `social.Delivery` and `item.Delivery` values (item's `InventoryChanged` after a move, a discard, an add to the wardrobe, a shop or a market command, its `WalletChanged` after the last two, a seller's `MarketSold`, and its `PiecesAdded`). No module imports the client protocol or the push package.
- **The raise site names the audience.** In a map, `i.only(p, ...)` is one player, `i.everyone(...)` the whole map, and `i.blow`, `i.atSource`, `i.atEnds` and `i.atSourceAndPoint` those who watch where a blow, an attack, a skill or a mob's attack happens (`raised` keeps the audience, and cells are resolved as the tick ends). Every module tells a player the same way: it calls its own `Push` port, `Push(to kernel.Address, event) bool`, with who hears it (a character, a connection, an account or a login session) and an event of its own types. The wiring fills each module's port from `internal/infra/push`'s router; the module never learns which connection, and the bool says whether anyone was there to hear: a map drops a player no one holds, and pvp marks a missed match told only when it was heard.
- **An event that opens a join is `instance.Starting`, and one that changes the player's map is `instance.Entering`.** The world's sink turns them into the delivery's `Starts` and `MapID`, so the adapter reads no event's type.
- **`internal/infra/push` turns an event into the client's message and writes it to the player's outbox:** the `Router` is an address book of the open connections, filled by the players' registry alone (`Open`, `Close`, `Play`, `Login`); its ports (`World()`, `Item()`, `Pvp()`, `Social()`, `Account()`) are what the wiring hands each module as its `Push`. A push to an address the book does not hold is refused, not queued. The connection is an `online.Endpoint`: the router asks it for its `Queue`, which the `Outbox` implements, and for the end of a session or a detach (the world holds the player on no map: the server joins it again) it calls `End` or `Detached`, never waiting for them. A close takes the connection out of the book only after its leave and offline have reached the modules, so a push in between is heard rather than refused (a refusal would take the player off a match). The senders `push.World`, `push.Social`, `push.Pvp` and `push.Item` make no goroutine: each asks `message` for the event's message (a world event's is made on the connection's writer) and hands it to the queue. `online.WelcomeParts` carries the whole Welcome's parts, as each module left them, to `message.Welcome`, and `message.Ending` and `message.Kick` make the close of a session's end. Push imports the modules' events and the players' ports, and `message` builds without importing push.
- **A frame is cut where it is sent, but encoded where it is written.** A map's stream splits a world `Frame` into one `world.Framed` per recipient, all holding the same frame, and pushes each to its recipient's connection; the tick never encodes. `push.World` queues a deferred message (`wsconn.Deferred`) that the connection's writer resolves on its own goroutine, in order with the messages around it, through the router's `Cache`, which encodes each part once for every recipient who sees it and forgets a frame's encodings with the frame. The same cache keeps the message of an event raised to an audience (a blow, an attack, a skill, a death, a line of chat); it is a bounded LRU (`hashicorp/golang-lru/v2`) of 2048 messages. An event is read later, so it must not change after its push. One that is no message is logged and skipped, and the messages around it keep their order. World deliveries still go through the outbox's `DeliverWorld`, for the tick shift, the map and the join's start.
- **A handler may import `internal/infra/push` and its `message` package, which import no handler:** the account's takes `message.Kick`, and the world's `message.ItemStats` for the item's roll its responses show as the push messages do.
- **Layer rules hold it** (`.golangci.yml`): no application, adapter, model or repository package imports `internal/infra/push` (`push-is-wired`); the push package and `message` import no handler and no adapter (`push-below-handlers`), and `message` never imports the push package that sends (`message-below-push`); and the players import no push package: they declare the `Book`, `Endpoint` and `Queue` ports, which the router and the outbox implement, and the push package imports their package for those types (`infra-below-application`, `players-private`).
- **What is tested:** a row for each world, social, pvp and item event is in `internal/infra/push/message`'s tests, which also pin the Welcome's parts and the end reasons' messages; `TestEveryWorldEventHasAMessage` lists the events a map raises and fails for one with no message, and the world's tests read the events themselves, as they were raised.

### Streams

What goes to a player is a `Push`, not a stream. One stream is left, social's memberships, which feeds the world's party copy:

- **A producer's facade has `Subscribe() *hub.Sub[Event]`** over a hub it owns, with a bounded queue (social's memberships, 4096, `membershipsQueue`); a full subscriber is closed.
- **`hub.Follow` follows a subscription** for a consumer: `subscribe` opens one, then `sync` hands over what comes first (the party table); after a break it calls `OnBreak` so the consumer resyncs, and resubscribes after a wait doubling from 10 ms to 1 s (`minBackoff` and `maxBackoff` in `pkg/hub/follow.go`) with each wait jittered ±50%, reset once a subscription held past 1 s. A panic in `sync` or in handling an event breaks the subscription and is counted.
- **Kept and tested:** the publisher never blocks, a full subscriber is closed, and the consumer resubscribes and resyncs. One process has one boot, so a break always means a resync.

## 4. One process

- **One process, which the wiring builds the modules on and `internal/startup/jobs` adds their jobs to** (`internal/startup/process`):
  - one Prometheus registry;
  - one panic counter, labelled by module;
  - the Go and process collectors once;
  - one tracer provider (`service.name` is `finga`), with `otel.SetErrorHandler` called once;
  - one logger, each module's carrying `module`.
  - the running itself: `Run` binds every listener or none, serves, supervises the tasks (a restartable one restarts with backoff and is counted, a vital failure, a panic or a listener's failure stops the process) and, on any stop, drops readiness, runs the drain steps, stops the listeners, then the tasks; the exit error joins every fatal failure; the ops listener serves `/healthz`, `/readyz` and `/metrics`.
- **Listeners:**
  - public HTTP (REST and `/ws`) on 8080;
  - ops (health, readiness and `/metrics`) on 9100;
  - and, in dev and CI only, the admin API (section 7).
- **The deploy** probes `/readyz` on the ops port; the game's container has no health check of its own.
- **Database:**
  - One pgx pool for the modules that have tables (account, character, item and pvp), from `dbx.Open` once, as the process is built.
  - Transaction metrics carry the module whose store ran the transaction, and the facade call it served as `operation` (`other` outside a call): `finga_db_tx_duration_seconds{module,operation}` and `finga_db_tx_retries_total{module,operation}`. The call's method travels in its context, so a call made inside another module's call is named by its own method.
- **Game data loads once,** and the modules that need it share the read-only copy.

### Draining on SIGTERM

1. Readiness goes off.
2. The server stops accepting, sends every player `Kicked{server_restart}`, and closes the sockets.
3. World flushes its checkpoints and its pending item batches.
4. Every module's tasks stop.
5. The database pool closes, then the tracer flushes.

A second signal kills at once. The whole drain runs within `shutdown_grace`.

### When a goroutine fails

The process decides what a failure does, by what the goroutine owns:

- **A call** (a facade method): recovered and returned as `kernel.ErrInternal` (section 3).
- **A connection or a request:**
  - the transport's per-player command or action goroutine closes that player's socket, so they reconnect;
  - an HTTP handler answers 500.
  - The game goes on for everyone else.
- **A restartable task,** a loop that keeps no live game state of its own:
  - Examples:
    - item's retention;
    - account's session watch and retention;
    - social's sweeps and retention;
    - world's party copy.
  - The process restarts it with backoff, 100 ms to 5 s (`restartFirst` and `restartMax` in `internal/startup/process/run.go`).
  - It counts `finga_task_restarts_total{module,task}` and logs the panic with its stack.
  - Streams resync through `OnBreak`, as after any break.
- **A vital task,** one that owns live game state: world's map tick loops, its persistence loop, and its `itemcalls` workers, which hold players' pending items.
  - A failure drains the process as on SIGTERM. The other maps flush their checkpoints and pending batches, and players are kicked with `server_restart`.
  - Then the process exits non-zero, and Compose's restart policy starts it again.
  - Players reconnect to the restarted process.
- **Each task says which it is** when it's registered (`p.Task(module, name, run, process.Restartable)` or `process.Vital`; the module's recorder, `p.Recorder(module)`, records its panics). There's no default, so every new task chooses. Every module's jobs are registered in one place, `internal/startup/jobs`, a file a module listing each job's name, kind and what it calls, which `dependencies.Run` adds after the modules are built and before the process runs; a module's constructor registers none. The players' streams and their drain are in `jobs/players.go`.

## 5. Config

One file, `server/config/config.yaml`, strict. Its shared sections are followed by one section per module that has settings:

```yaml
http: {addr: ":8080", account_limit: {per_second, burst}}
ops: {addr: ":9100"}
admin: {addr: "127.0.0.1:9200", enabled: false}
shutdown_grace: ...
log: {...}
tracing: {otlp_endpoint: ...}
database: {url: ..., max_conns: ...}
data_dir: data
ws: {hello_timeout, command_queue, limits: {...}, ...}
account: {password, sessions}
players: {connections: {join_timeout, check_interval}}
item: {...}
world: {...}
social: {...}
```

- The Go types are `config.Config` and its sections (`HTTP`, `WS`, `Account`, `Players`, `Item`, `World`, `Social`). Character, economy and pvp have no section of their own; the WebSocket's per-message rate limits (`ws.limits`, with a row for pvp, inventory, chat and the rest) are under `ws`.
- **Overrides** are `FINGA_<PATH>`, including the module, as in `FINGA_WORLD_<KEY>`.

## 6. Monitoring

- **Metric names keep their `finga_*` names.**
- **Alloy scrapes one target, `finga:9100`, as `service="finga"`.** A `module` label sits on the metrics that are shared across modules: panics, database transactions, retention, task restarts.
- **Dashboard:**
  - The Requests and commands row shows REST requests and WebSocket commands per second, the refused ones by route or command and code, and p99.
  - Transactions and panics group by module, and the logs panel selects `{service="finga"}` and splits by the `module` attribute.
- **There are no alert rules.**

## 7. Tools

- **`cmd/migrate`** applies the one migration sequence under goose's session lock, in one table (`goose_db_version`). The game binary never migrates; Compose runs it as a one-shot service.
- **`cmd/tools/testers` uses a private admin API:**
  - HTTP on its own address, off by default.
  - Dev Compose and CI turn it on. Prod never does, and its overlay points testers at `production.invalid`. The admin API has a pin and a check:
    - the prod overlay pins `admin.enabled` to false;
    - CI renders the prod Compose config and fails if the admin API is on.
    - It writes as a session's account and grants items, so it must never reach prod.
  - It listens on its own address, never the public or ops listener, so neither nginx nor a scrape can reach it.
  - Its endpoints are the calls testers makes (characters' progress, inventory and item grants), written through the modules' facades. The item and idempotency rules therefore hold.
  - Testers keeps driving the server for the rest.
- **`cmd/tools/bot`** is a WebSocket client that reads the game's metrics on ops (9100).

## 8. Infra and CI

- **Image:** one `finga` image from `cmd/finga`, plus the `migrate` image (and `testers`, for local stacks); one build stage compiles them and each image holds its binary and config. The `migrate` image holds no game data.
- **Compose, dev and prod:** one `finga` service (public 8080, ops 9100, and admin in dev). nginx routes to it, and monitoring scrapes it.
- **`deploy.yml`:** the image matrix is `[finga, migrate]`.
- **`deploy.sh`:** pulls, stops if asked, starts what Compose lists, then runs the health and URL checks.
- **Makefile:** `run` starts one process, `make test` covers everything, and `breaking` runs on the client contract only.
- **CI:**
  - Lint (`golangci-lint` with the depguard layer rules, `buf`), `cover-go` split into a coverage job and two race jobs, the web job, the Compose job (smoke, testers, edge and `prod-check`) and the infra checks.

## 9. Tests

- **End to end:** `newStack` builds the game on the harness in `server/test/e2etest` (the wiring of `internal/startup/wiring`), with real Postgres from `pgtest`. A restart in a test is a whole-app restart, and players reconnect with their sessions.
- **Process tests:** they build the `finga` binary. A SIGTERM saves the players, and a `kill -9` during pickups loses and duplicates nothing; the game comes back from the last checkpoint.
- **Fault injection:** an item failure during world's batches is tested by composing the game in the test with an item facade that fails a set number of calls (`TestGrantsTheItemModuleFailsLandOnceEach`). It's assembled in the test's composition, not as test-only API.
- **Rule tests** (`test/rules`):
  - **layers:** no layer reaches what it must not, even through another package; `TestModulesMeetAtFacades`: a module imports another only at its facade, and the module graph has no cycles;
  - **model errors:** a model package declares no exported error, as its failures are the kernel's rules;
  - **facade calls:** every facade method starts a call; **kernel rules:** each rule has exactly one row, in a handler, with a reason of its own, and item and character declare no retryable rule;
  - **no unrecovered goroutine** (section 2);
  - **handlers:** every client message has exactly one route;
  - **copy rows:** every map event and every pvp and social delivery has a row in the copy test of its push package;
  - **ctx names, stamping, timestamps, one query, docs, the edge's nginx config and the race shards:** each its own test.
- **Unit tests** sit with their code. A conversion that changes something has a table-driven test of its fields (item's `copies_test.go`), and each module an `errortable_test.go` pinning every model error to its kernel error, reason and retry behaviour.

## 10. When things fail

| Failure | What happens | Why it is safe |
| --- | --- | --- |
| A module panics during a call | The request or command that made it fails with an internal error; the panic is counted and logged | The edge recovers it: the request middleware, the WebSocket chain, `Recorder.Do`, the item-call pool, a save's own recover |
| A stream consumer falls behind | Its subscription is closed; it resubscribes and resyncs | The hub never blocks the publisher |
| The process crashes | Every player is disconnected and reconnects; world restarts from its last checkpoints | The client already reconnects after a restart; checkpoints are frequent |
| A deploy | Every player gets `Kicked{server_restart}`, then reconnects | The drain kicks players before world flushes |
| Postgres is down | Logins and item writes fail; the world keeps ticking and retries its saves | The tick never waits on the database |
| A restartable task panics | It restarts within 5 s; a stream it fed resyncs | The process restarts it with backoff and counts it |
| A vital task panics: a map's tick, world's persistence, or an `itemcalls` worker | Every player is kicked with `server_restart` and reconnects to a fresh process | The process drains, flushing what it can, and exits; Compose restarts it from checkpoints |
| A connection's goroutine panics | That player's socket closes and they reconnect | It's recovered per connection; nobody else notices |

## 11. Decisions

1. **`cmd/tools/testers` uses a private admin API** that writes through the modules. It's on in dev and CI, off in prod, and on its own address, never the ops port.
2. **Starter items stay an idempotent call,** not one transaction. A transaction across modules would tie one module's store to another's tables.
3. **Metric names stay `finga_*`.** A `module` label sits on the metrics that are shared across modules.
4. **Panics are recovered at the edges** and **spans and metrics are taken there too**, so one module's bug fails a request or a command, not the game, and traces and the dashboard keep their detail.
5. **A failed goroutine fails what it owns:** a call, a connection, or a task. Restartable tasks restart with backoff. Vital ones (world's map loops, persistence and `itemcalls` workers) drain and exit the process. No bare `go`.
6. **The admin API is pinned off in prod,** and CI checks the rendered prod config.
7. **The players are their own package:** a player's connection is the player's login, and nothing calls the players, so the code that calls every other facade on a Hello sits there without a cycle.
8. **Handlers are by module over a shared transport,** registered and never imported; they take what comes in and build the responses, and the push packages build what the server pushes.

## 12. Alternatives considered

- **Keeping six services:** see section 1.
- **Merging without facades,** with modules importing each other's packages directly: simpler at first, but the boundaries would erode and a later split would be a rewrite.
- **Facade types always the model's own,** with no conversion code: every internal change to them would be a contract change. The facade aliases the model's type only where the two already match, and declares its own where the contract differs.
- **Testers writing to Postgres directly:** it would skip the item rules and idempotency, and it's safe only while the characters are offline.
- **Keeping gRPC between modules inside one process:** it keeps the plumbing, the error maps, and the conversion costs for no isolation.
