package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message,omitempty"`
		Field   string `json:"field,omitempty"`
	} `json:"error"`
}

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

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	logLevel := flag.String("log-level", "info", "log level: debug|info|warn|error")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: parseLevel(*logLevel),
	}))
	slog.SetDefault(logger)

	startedAt := time.Now()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		uptime := int64(time.Since(startedAt).Seconds())
		writeJSON(w, http.StatusOK, map[string]any{
			"status":   "ok",
			"uptime_s": uptime,
			"tick_hz":  20,
			"env":      []string{},
		})
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, _ *http.Request) {
		env := errorEnvelope{}
		env.Error.Code = "NOT_READY"
		writeJSON(w, http.StatusServiceUnavailable, env)
	})

	server := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	if err := <-errCh; err != nil {
		slog.Error("http.serve.exit", "error", err.Error())
		os.Exit(1)
	}
}
