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

## Assumptions + tradeoffs

Locked decisions and defaults:

- Units: lat/lon in degrees, altitude in meters, speed in m/s, heading in `[0,360)`.
- Position math uses equirectangular approximation with Earth radius `R = 6_371_000`.
- Sim loop is wall-clock at 20 Hz (`dt=50ms`), with `timestamp_unix_ms = time.Now().UnixMilli()`.
- Single sim-actor goroutine owns mutable state; command ingestion is channel-based.
- Command channel depth is `16`; enqueue timeout is `100ms` and returns `503 BACKPRESSURE`.
- Latest snapshot is published via `atomic.Pointer`; `/state` reads via `.Load()`.
- Broadcaster uses per-subscriber channel depth `16`, drop-oldest, and overflow kick at `200` consecutive drops.
- Horizontal control defaults: turn rate `3 deg/s`, accel cap `2 m/s^2`, default speed `100 m/s`.
- Vertical control defaults: `vz_p_gain=0.5`, `vz_max=5 m/s`.
- Arrival tolerance defaults: `50m` horizontal, `10m` vertical.
- Command semantics: new goto/trajectory supersedes active command; stop is RTL-to-spawn then idle; hold freezes in place.
- Environment order per tick: humidity caps, then wind drift, then terrain clamp.
- Dependencies are Go standard library only.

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
| `--turn-rate-dps` | `3` | Max turn rate (deg/sec) |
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
