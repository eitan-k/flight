package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/eitan-k/flight/internal/api"
	"github.com/eitan-k/flight/internal/env"
	"github.com/eitan-k/flight/internal/pubsub"
	"github.com/eitan-k/flight/internal/sim"
)

func parseLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	logLevel := flag.String("log-level", "info", "log level: debug|info|warn|error")
	startLat := flag.Float64("start-lat", 32.0853, "spawn latitude")
	startLon := flag.Float64("start-lon", 34.7818, "spawn longitude")
	startAlt := flag.Float64("start-alt", 1000, "spawn altitude in meters")
	turnRate := flag.Float64("turn-rate-dps", 30, "max turn rate in deg/s")
	vzMax := flag.Float64("vz-max", 5, "max vertical speed in m/s")
	vzPGain := flag.Float64("vz-p-gain", 0.5, "vertical proportional gain")
	accelMax := flag.Float64("accel-max", 2, "max acceleration in m/s^2")
	defaultSpeed := flag.Float64("default-speed", 100, "default cruise speed in m/s")
	tolHoriz := flag.Float64("tol-horiz-m", 50, "horizontal arrival tolerance in meters")
	tolVert := flag.Float64("tol-vert-m", 10, "vertical arrival tolerance in meters")
	humidityEnabled := flag.Bool("humidity", false, "enable humidity effect")
	humidityValue := flag.Float64("humidity-value", 0, "humidity value in [0,1]")
	terrainEnabled := flag.Bool("terrain", false, "enable terrain effect")
	terrainSeed := flag.Int64("terrain-seed", 42, "terrain noise seed")
	terrainSafety := flag.Float64("terrain-safety", 30, "terrain safety margin in meters")
	windEnabled := flag.Bool("wind", false, "enable wind effect")
	windSpeed := flag.Float64("wind-speed", 0, "wind speed in m/s")
	windFromDeg := flag.Float64("wind-from-deg", 0, "direction wind is blowing from in degrees")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: parseLevel(*logLevel),
	}))
	slog.SetDefault(logger)

	startedAt := time.Now()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmdCh := make(chan sim.Command, 16)
	signalCh := make(chan struct{}, 1)
	var snapshot atomic.Pointer[sim.Snapshot]
	stateStream := pubsub.NewBroadcaster[sim.Snapshot]()
	warningStream := pubsub.NewBroadcaster[sim.Warning]()
	var envEffects []env.Environment
	var envNames []string
	if *humidityEnabled {
		envEffects = append(envEffects, env.Humidity{
			Value:    *humidityValue,
			MaxSpeed: *defaultSpeed,
			VzMax:    *vzMax,
		})
		envNames = append(envNames, "humidity")
	}
	if *windEnabled {
		envEffects = append(envEffects, env.Wind{
			SpeedMS: *windSpeed,
			FromDeg: *windFromDeg,
		})
		envNames = append(envNames, "wind")
	}
	if *terrainEnabled {
		envEffects = append(envEffects, &env.Terrain{
			Seed:    *terrainSeed,
			SafetyM: *terrainSafety,
		})
		envNames = append(envNames, "terrain")
	}
	environment := env.NewComposite(envEffects...)
	simCfg := sim.Config{
		StartLat:      *startLat,
		StartLon:      *startLon,
		StartAlt:      *startAlt,
		TurnRateDPS:   *turnRate,
		VzMax:         *vzMax,
		VzPGain:       *vzPGain,
		AccelMax:      *accelMax,
		DefaultSpeed:  *defaultSpeed,
		TolHorizM:     *tolHoriz,
		TolVertM:      *tolVert,
		Now:           time.Now,
		Tick:          50 * time.Millisecond,
		DrainDeadline: 100 * time.Millisecond,
	}
	go sim.Run(ctx, cmdCh, &snapshot, signalCh, environment, simCfg)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-signalCh:
				cur := snapshot.Load()
				if cur == nil {
					continue
				}
				stateStream.Publish(*cur)
				for _, w := range cur.Warnings {
					code, msg := splitWarning(w)
					warningStream.Publish(sim.Warning{
						Code:    code,
						Message: msg,
						Context: map[string]any{"timestamp_unix_ms": cur.TimestampMs},
					})
				}
			}
		}
	}()

	router := api.NewRouter(api.Handlers{
		StartedAt: startedAt,
		TickHz:    20,
		EnvNames:  envNames,
		CommandCh: cmdCh,
		Snapshot:  &snapshot,
		States:    stateStream,
		Warnings:  warningStream,
		Env:       environment,
	})

	server := &http.Server{
		Addr:              *addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("http.listen", "addr", *addr)
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		slog.Info("http.shutdown", "reason", ctx.Err().Error())
	case err := <-errCh:
		if err != nil {
			slog.Error("http.listen.failed", "error", err.Error())
			os.Exit(1)
		}
		return
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("http.shutdown.failed", "error", err.Error())
		os.Exit(1)
	}
	stateStream.Close()
	warningStream.Close()

	if err := <-errCh; err != nil {
		slog.Error("http.serve.exit", "error", err.Error())
		os.Exit(1)
	}
}

func splitWarning(raw string) (string, string) {
	parts := strings.SplitN(raw, ":", 2)
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	return "ENV_WARNING", raw
}
