# Airborne Flight Simulator Backend

Go HTTP/JSON backend that simulates a single aircraft with an actor-style sim loop and command endpoints.

## Quickstart (Windows PowerShell)

```powershell
go build ./...
go run ./cmd/flightsim
curl.exe -s http://127.0.0.1:8080/health
```

## Quickstart (bash)

```bash
go build ./...
go run ./cmd/flightsim
curl -s http://127.0.0.1:8080/health
```

## API Examples (placeholder)

- `GET /health`
- `GET /state`
- `POST /command/goto`
- `POST /command/trajectory`
- `POST /command/stop`
- `POST /command/hold`
- `GET /stream`

Detailed `curl.exe` and PowerShell examples are added in later milestones.

## Assumptions + tradeoffs

These locked decisions are copied from the execution plan.

- Lat/lon are degrees; altitude is meters; speed is m/s; heading is degrees clockwise from north in `[0, 360)`.
- Distance and bearing use an equirectangular approximation with `R = 6_371_000` m.
- Wall-clock simulation runs at 20 Hz (`dt = 50 ms`), with `timestamp_unix_ms = time.Now().UnixMilli()`.
- A single sim-actor goroutine owns mutable aircraft state (no state mutex).
- Command channel is buffered to 16; command enqueue timeout is 100 ms, returning `503 BACKPRESSURE` on timeout.
- Snapshot publication uses `atomic.Pointer[Snapshot]`; `/state` reads with `.Load()`.
- Turn rate cap defaults to `3 deg/s`; vertical uses P-control (`kp=0.5`) with `vz_max=5 m/s`.
- Horizontal accel/decel cap defaults to `2 m/s^2`; default cruise speed is `100 m/s`.
- Arrival tolerance defaults to 50 m horizontal and 10 m vertical; pass-abeam is not implemented.
- Command semantics: new goto/trajectory overrides active command; stop returns to spawn then idles; hold freezes in place.
- External dependencies are limited to Go standard library only.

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
