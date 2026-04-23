package api

import (
	"net/http"

	webui "github.com/eitan-k/flight/web"
)

func NewRouter(h Handlers) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /state", h.State)
	mux.HandleFunc("GET /stream", h.Stream)
	mux.HandleFunc("POST /command/goto", h.Goto)
	mux.HandleFunc("POST /command/trajectory", h.Trajectory)
	mux.HandleFunc("POST /command/stop", h.Stop)
	mux.HandleFunc("POST /command/hold", h.Hold)
	mux.Handle("/", webui.Handler())
	return Recover(LimitBody(mux))
}
