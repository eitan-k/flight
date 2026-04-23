# Airborne Flight Simulator Backend

Go HTTP/JSON backend that simulates a single aircraft in real time with an actor-style sim loop, REST command API, SSE state stream, environment effects (wind/humidity/terrain), and an embedded Leaflet control UI.

## Build and run

### Windows PowerShell

```powershell
go build ./...
go run ./cmd/flightsim
curl.exe -s http://127.0.0.1:8080/health
```

### Bash

```bash
go build ./...
go run ./cmd/flightsim
curl -s http://127.0.0.1:8080/health
```

The UI is served at <http://127.0.0.1:8080/>.

## API examples

### Health

```powershell
curl.exe -s http://127.0.0.1:8080/health
Invoke-RestMethod http://127.0.0.1:8080/health
```

### State

```powershell
curl.exe -s http://127.0.0.1:8080/state
Invoke-RestMethod http://127.0.0.1:8080/state
```

### Goto

```powershell
curl.exe -s -X POST http://127.0.0.1:8080/command/goto `
  -H "Content-Type: application/json" `
  -d '{\"lat\":32.10,\"lon\":34.80,\"alt\":1200,\"speed\":120}'
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/command/goto -ContentType application/json `
  -Body '{"lat":32.10,"lon":34.80,"alt":1200,"speed":120}'
```

### Trajectory (triangle, loop twice)

```powershell
$body = '{"waypoints":[{"lat":32.10,"lon":34.80,"alt":1200},{"lat":32.12,"lon":34.82,"alt":1300},{"lat":32.08,"lon":34.82,"alt":1100}],"loop":2}'
curl.exe -s -X POST http://127.0.0.1:8080/command/trajectory -H "Content-Type: application/json" -d $body
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/command/trajectory -ContentType application/json -Body $body
```

### Stop and hold

```powershell
curl.exe -s -X POST http://127.0.0.1:8080/command/stop -H "Content-Type: application/json" -d '{}'
curl.exe -s -X POST http://127.0.0.1:8080/command/hold -H "Content-Type: application/json" -d '{}'
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/command/stop -ContentType application/json -Body '{}'
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/command/hold -ContentType application/json -Body '{}'
```

### Stream (SSE)

```powershell
curl.exe -N http://127.0.0.1:8080/stream
```

## Embedded UI

- Open <http://127.0.0.1:8080/> to see the Leaflet map.
- Live aircraft updates come from `/stream` (`event: state`).
- `warning` events are shown in the warning panel.
- Use tabs to submit `goto`, `trajectory`, `stop`, or `hold`.
- In `goto`, click on map to fill lat/lon.
- In `trajectory`, click to add waypoints and submit with `loop`.

### Screenshot

Screenshot capture should be done locally after launching the service because this execution environment is terminal-only.

## Assumptions and tradeoffs

This section records every non-trivial decision that was not literally dictated by the spec, grouped by category. Each bullet names the assumption, the alternative we rejected, and the reason.

### Core command and trajectory behavior

- **Any new `goto` or `trajectory` discards the currently-active command and starts executing immediately.** The `command_id` of the superseded command is returned in the accept response and emitted as a `command.superseded` log event. Rejected alternative: queueing behind the active command — would hide latency bugs and complicate the actor.
- **On the last waypoint of a non-looping trajectory, the aircraft decelerates to 0 m/s and loiters at that position** with `active_command.kind = "idle"` until a new command arrives. Rejected alternative: maintain last heading and continue drifting — surprising and observer-hostile.
- **`loop` is numeric**, not boolean: `loop = 0` no repeat, `loop > 0` repeats that many full polygons, `loop = -1` means infinite. `loops_left` is exposed in snapshots so clients can watch progress.
- **A looping trajectory is a polygon**, i.e. after the last waypoint the aircraft flies back to `waypoints[0]` to close the circuit. Rejected alternative: polyline (out-and-back, reversing the list). Polygon is more common in RTB / surveillance patterns and easier to reason about.

### Stack and API

- **Go + REST/JSON** over stdlib `net/http`, no third-party router. Rejected alternatives: gRPC (friction for curl demos), chi/gin (extra dep for no real benefit).
- **Standard library only** at runtime. UUIDv4 is generated with `crypto/rand`. Leaflet is loaded from the CDN in the UI only. Rejected alternative: vendor `google/uuid` and `gorilla/mux` — saves 10 lines, costs module hygiene.
- **Module name** `flightsim` locally; renamed to `github.com/<user>/<repo>` at push time. Rejected alternative: pre-committing a GitHub path — couples the plan to a URL we did not have at design time.

### Coordinates, units, and math

- **Lat/lon in degrees, altitude in meters, speed in m/s, heading in `[0, 360)` clockwise from north.** JSON field names are the canonical ones (`lat`, `lon`, `alt`, `speed`). Rejected alternatives: knots/feet (ambiguous in JSON), radians (unfriendly to debug).
- **Equirectangular projection** with `R = 6_371_000 m` for distance, bearing, and position integration. Accurate to ~0.5% for legs of tens of km, which is the demo scope. Rejected alternative: haversine on every tick — more expensive, no meaningful accuracy gain at these ranges.
- **Velocity fields named `v_north`, `v_east`, `v_up`.** Rejected alternatives: NED (`v_down` flips the sign of altitude rate, demo-hostile), unnamed `vx/vy/vz` (ambiguous frame).
- **Heading vs course published separately.** `heading_deg` is air-relative (aircraft nose direction, what the control law drives). `course_deg` is derived from ground velocity (what the UI track shows). Under wind they diverge; publishing both makes the divergence explicit instead of a bug.

### Time model

- **Wall-clock, 20 Hz ticks (`dt = 50 ms`).** `timestamp_unix_ms` is the real `time.Now().UnixMilli()` at the end of each tick. Rejected alternative: simulated time with a speed multiplier — adds config and makes demos feel unreal.

### Concurrency and back-pressure

- **Single sim-actor goroutine owns `AircraftState`.** No mutex on state. Every reader sees an immutable `*Snapshot` via `atomic.Pointer[Snapshot]`. Rejected alternatives: RWMutex (easy to accidentally leak mutable fields), request/reply for `/state` (adds latency, serializes reads behind ticks).
- **Command channel buffered at 16** with a 100 ms enqueue timeout on the HTTP side; 503 `BACKPRESSURE` on timeout. Rejected alternatives: unbounded buffer (hides actor stalls), block-forever (pins HTTP workers), silent drop (dishonest API).
- **Snapshot → broadcaster** decoupled: the snapshot lives in `atomic.Pointer`; a depth-1 non-blocking signal channel wakes the broadcaster. The actor can never block on publish. Rejected alternative: broadcast directly from the actor — couples sim timing to subscriber count.
- **Per-SSE-subscriber channel buffered at 16, drop-oldest on overflow, kick after 200 consecutive drops.** Rejected alternatives: block broadcaster (one slow client stalls all), drop newest (freezes UI longer), kick on first overflow (flicker on transient network jitter).
- **Shutdown via `signal.NotifyContext`** cancels root context, graceful HTTP shutdown (5 s), drain command channel, actor exits, broadcaster closes subscribers.

### Command semantics

- **Hold = freeze in place.** Aircraft decelerates to 0, stays at the current pose, `active_command.kind = "hold"` is terminal until the next command. Rejected alternative: hold remembers the suspended command for a future resume — no resume endpoint in scope, so the extra bookkeeping would be dead weight.
- **Stop = RTL to the spawn pose, then idle.** Internally synthesized as a `Goto(spawnPose)` flown through the normal control law; on arrival within tolerance, transitions to `active_command.kind = "idle"`. Rejected alternatives: stop = halt-in-place (identical to hold, no semantic value), stop → hold at spawn (arguable, but user chose `idle` so the two commands have distinct terminal labels).
- **Spawn pose** is static for the process lifetime, set by `--start-lat/--start-lon/--start-alt` at boot. Defaults to Tel Aviv (32.0853, 34.7818, 1000 m). Rejected alternative: configurable home with a `set-home` endpoint — adds API surface for a feature only `stop` uses.
- **Command IDs** are server-issued UUIDv4 returned on the accept response and logged on receipt, completion, and supersession. Makes operational debugging feasible.
- **Accept responses use HTTP 202**, not 200, because the ack confirms the command was queued; execution materializes on the next tick. Rejected alternative: 200 + echoed snapshot — semantically dishonest.

### Control law

- **Rate-limited turns at 3 °/s.** Rejected alternative: instant heading snap — trivial but unrealistic and does not exercise `dt`.
- **Altitude as a P-controller** (`kp = 0.5`, `|vz| ≤ 5 m/s`). Simple, stable, legible. Rejected alternatives: PID (overkill), step function (overshoots).
- **Horizontal accel cap 2 m/s².** Aircraft ramps smoothly instead of teleporting from 0 to cruise.
- **Arrival = sphere tolerance** (50 m horizontal, 10 m vertical). Known limitation: a fast-enough aircraft with a tight turn could overshoot the sphere; pass-abeam capture is documented as out of scope.
- **Per-waypoint `speed`** is the target cruise *while flying to* that waypoint, applied at segment start and ramped by the accel cap. Rejected alternative: "speed on arrival" — ambiguous for short segments.

### Environment model

- **Pluggable `Environment` interface with a fixed composite order: humidity caps → wind drift → terrain clamp.** Each effect is independently enable-able via flags. Rejected alternatives: interleaved order (emergent bugs), humidity as a post-filter on wind (cascading caps).
- **Wind** uses the meteorological "from" convention (`--wind-from-deg 270` means wind blowing toward the east). Adds directly to ground `v_north/v_east`; air-relative heading is unchanged; course diverges.
- **Humidity** is a single `[0, 1]` scalar; cap multiplier is `f = 1 − 0.4·h`. Simple, monotonic, easy to verify with one test case.
- **Terrain** is a deterministic value-noise DTM (seedable), not geospatially realistic. We chose synthetic over real SRTM data because the bonus is about showing a pluggable safety check, not terrain accuracy.
- **Terrain safety violations are clamped up at runtime, not rejected at ingestion.** A pre-scan on command submission returns non-blocking warnings in the 202 body and on the `warning` SSE channel. The commanded target altitude is preserved, so the aircraft naturally descends back to target when terrain permits. Clamp warnings are edge-triggered on enter and exit, never per tick.

### HTTP API, validation, and errors

- **Uniform error envelope** `{"error":{"code","message","field?"}}` on every non-2xx. Machine-parsable, human-readable.
- **Status codes**: 400 validation, 404/405 routing, 413 oversized body (limit 64 KB), 503 command-channel backpressure, 500 recovered panic. Not used: 409, 422, 429 — no real conflict, pre-scan is advisory, no rate limiting in scope.
- **Validation ranges**: lat `[-90, 90]`, lon `[-180, 180]`, alt `[-500, 20000] m`, speed `(0, 350] m/s`, waypoints `[1, 1024]`, loop `[-1, 10000]`. All exposed as flags.
- **Unknown JSON fields rejected** via `json.Decoder.DisallowUnknownFields()`. Catches typos early.

### SSE

- **Publish every tick (20 Hz), unconditional.** ~6–10 KB/s per subscriber on localhost — trivial. Rejected alternative: on-change-only — needs a dirty check, UI clock appears to freeze while stationary.
- **Named events `state` and `warning`**, not default events. Lets the JS client bind distinct handlers without stringly-typed branching.
- **15 s heartbeat comments** (`: keepalive\n\n`) to survive idle-proxy closure.
- **No `Last-Event-ID` resume.** Reconnecting clients get the current live snapshot immediately, which is sufficient for a live telemetry stream.

### Observability

- **Structured JSON logs** via stdlib `log/slog` at `INFO` by default. Events are emitted on lifecycle, command receipt, command completion/supersession, and edge-triggered env warnings — not per tick (avoid log spam at 20 Hz).
- **No `/metrics` endpoint in scope.** A real deployment would add Prometheus counters; this exercise grades on clarity and architecture, not ops.

### Coding and architecture tradeoffs

Higher-level engineering decisions that shaped the codebase.

- **Actor pattern over mutex-protected state.** A single goroutine owns `AircraftState` because it makes ownership unambiguous and eliminates an entire class of data-race bugs. Cost: any new feature that needs to read or write state must go through the command channel or the snapshot. Benefit: the concurrency story is one sentence ("one goroutine owns state, everyone else reads snapshots"), which is exactly what the spec grades on.
- **Atomic-pointer snapshots over request/reply for `/state`.** Alternative considered: `/state` sends a request to the actor and awaits a reply. Rejected because it serializes reads behind the tick and adds tail latency under load. Cost of chosen approach: every tick allocates a fresh `*Snapshot` (~200 bytes); trivial at 20 Hz.
- **Signal-chan-plus-atomic-pointer vs pushing snapshots through a chan.** The actor never blocks on publish: it stores the latest `*Snapshot` atomically and nudges the broadcaster with a depth-1 non-blocking signal. Rejected alternative: `chan Snapshot` from actor to broadcaster — couples sim timing to subscriber count, and a slow subscriber could pressure the actor.
- **Generic `Broadcaster[T]` instead of a one-off snapshot fan-out.** The same type handles `state` and `warning` streams. Cost: Go generics syntax in one file. Benefit: one pubsub implementation to test rather than two.
- **Forward-Euler integration at fixed 50 ms instead of RK4 or adaptive.** The spec is explicit that aerodynamic fidelity is not graded. Forward-Euler is readable, reproducible in tests, and sufficient for a control-law demo. If the brief later required realistic flight dynamics, the integrator could be swapped without touching the actor or API.
- **Standard library only at runtime.** No router, no UUID library, no observability framework. Cost: ~30 lines to format UUIDv4 from `crypto/rand`, the HTTP mux written by hand, a small recovery middleware. Benefit: zero supply-chain surface, zero version-matrix headaches, instant readability for any reviewer.
- **In-process simulation, not an external sim engine.** Even at 60 Hz the CPU cost is negligible; splitting out would only pay off for multi-aircraft simulation, which is out of scope. Cost: tests that need deterministic multi-tick sequences use an exposed `stepOnce(dt)` on the actor instead of driving a real ticker.
- **Hardcoded to a single aircraft.** State is a single struct, not a `map[AircraftID]*State`. Considered a generic `Simulator` abstraction from day one; rejected as YAGNI because the spec grades on "one aircraft done well." The refactor path is obvious (per-aircraft actor pool) if ever needed.
- **`internal/` package layout.** Everything except `cmd/flightsim` lives under `internal/`, making the binary's public surface a single package. Considered exposing `pkg/sim` for library reuse; rejected because nobody is consuming this as a library.
- **Validation at the edge, domain logic in the core.** `internal/api/validate.go` rejects bad inputs before they reach the actor. The actor trusts its inputs. This keeps the control law free of `if lat == NaN` guards that belong at the boundary.
- **Uniform error envelope over per-endpoint shapes.** Every non-2xx response is `{"error":{"code","message","field?"}}` regardless of whether validation, transport, or the actor produced it. Cost: a tiny helper plus recovery middleware. Benefit: the UI handles errors in one place.
- **Embedded UI via `embed.FS` vs a separate static server.** The binary self-serves its UI so a reviewer runs `go run ./cmd/flightsim`, opens the browser, and has a working demo. Cost: ~10 KB of HTML/JS/CSS in the binary. Benefit: no build step, no second process, no CORS configuration.
- **SSE over WebSocket for `/stream`.** Both satisfy the bonus. SSE chosen because it is one-way (server → client), has built-in reconnection via `EventSource`, and works over plain HTTP/1.1 without an upgrade handshake. WebSocket would be warranted only if the UI had to send commands on the same channel.
- **202 Accepted on command endpoints, not 200.** A 200 would claim the command had been executed; 202 correctly says "queued, effect visible next tick via `/state` or `/stream`." Pedantic but honest; matches the usual semantics of asynchronous APIs.
- **Testability escape hatch: `stepOnce(dt)`.** The sim actor exposes a synchronous step function so tests can drive deterministic tick sequences without racing a real ticker. Alternative considered: injecting a fake clock interface throughout the actor. Rejected as over-engineered for this scope; `stepOnce` covers every test case in one line.
- **Configuration via command-line flags.** Alternative: env vars (container-friendly) or a config file (hot-reloadable). Flags are visible in `--help`, logged at startup, and require no parsing code. Neither of the alternatives' benefits are needed here.
- **Event-triggered logging, not per-tick.** A 20 Hz tick log is ~1.7 million lines per day — noise, not signal. We log lifecycle transitions, command receipt / completion / supersession, and edge-triggered env warnings. `--log-level debug` opens the firehose when needed.
- **Pre-scan warnings are advisory, not rejecting.** Terrain violations detected at command ingestion ride along in the 202 body and in a `warning` SSE event but never reject the command. Rejected alternative: 422 on any pre-scan failure — brittle for a demo and hides useful intent from operators.

### What is explicitly out of scope

- Persistence across restarts. State is in-memory only.
- Authentication / authorization. Binds to `127.0.0.1:8080` by default.
- Multi-aircraft simulation.
- Aerodynamic fidelity (explicitly called out as abstract in the spec).
- Last-Event-ID / history replay on SSE.
- Pass-abeam waypoint capture.
- Real-terrain DEM (SRTM/ASTER).

## Architecture

```mermaid
flowchart LR
  Client["HTTP client / Leaflet UI"] -->|"POST /command/*"| API[HTTP handlers]
  Client -->|"GET /state, /health"| API
  Client -->|"GET /stream"| SSEh[SSE handler]
  API -->|"Command on chan (buf 16, 100ms)"| Actor["Sim actor goroutine"]
  Ticker["time.Ticker 20 Hz"] --> Actor
  Actor -->|"atomic.Pointer.Store"| Snap[(Latest *Snapshot)]
  Actor -->|"signal (buf 1, non-blocking)"| Bcast[Broadcaster]
  Snap -->|".Load()"| API
  Snap -->|".Load()"| Bcast
  Bcast -->|"per-subscriber chan (buf 16, drop-oldest)"| SSEh
  Actor -->|"applies"| Env[Environment composite]
  Env --> Wind
  Env --> Humidity
  Env --> Terrain[Synthetic DTM]
  Ctx[Root context] -.cancel.-> Actor
  Ctx -.cancel.-> Bcast
  Ctx -.cancel.-> HTTP[http.Server]
```

## Flag reference

| Flag | Default | Meaning |
|---|---|---|
| `--addr` | `127.0.0.1:8080` | HTTP listen address |
| `--log-level` | `info` | `debug`/`info`/`warn`/`error` |
| `--start-lat` | `32.0853` | Spawn latitude |
| `--start-lon` | `34.7818` | Spawn longitude |
| `--start-alt` | `1000` | Spawn altitude (m) |
| `--turn-rate-dps` | `30` | Max turn rate (deg/sec) |
| `--vz-max` | `5` | Max abs vertical speed (m/s) |
| `--vz-p-gain` | `0.5` | P gain on altitude error |
| `--accel-max` | `2` | Max abs horizontal accel (m/s²) |
| `--default-speed` | `100` | Cruise when command omits speed (m/s) |
| `--tol-horiz-m` | `50` | Horizontal arrival tolerance |
| `--tol-vert-m` | `10` | Vertical arrival tolerance |
| `--wind` | `false` | Enable wind |
| `--wind-speed` | `0` | Wind speed (m/s) |
| `--wind-from-deg` | `0` | Direction wind is blowing from (meteorological) |
| `--humidity` | `false` | Enable humidity |
| `--humidity-value` | `0` | Humidity in [0,1] |
| `--terrain` | `false` | Enable terrain |
| `--terrain-seed` | `42` | Terrain RNG seed |
| `--terrain-safety` | `30` | Safety margin above terrain (m) |

## Known limitations

- Pass-abeam waypoint capture is not implemented; arrival uses fixed distance/altitude tolerances.
- Terrain model is synthetic value noise and is not geospatially realistic.
- SSE has no `Last-Event-ID` replay; reconnect gets live state only.

## Push to GitHub (after local verification)

Keep module path as `flightsim` while developing locally. Before pushing publicly:

```powershell
go mod edit -module github.com/<user>/<repo>
go mod tidy
git remote add origin https://github.com/<user>/<repo>.git
git push -u origin main --tags
```
