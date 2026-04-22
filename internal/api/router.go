package api

import "net/http"

func NewRouter(h Handlers) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /state", h.State)
	mux.HandleFunc("POST /command/goto", h.Goto)
	mux.HandleFunc("/command/trajectory", h.NotImplementedCommand)
	mux.HandleFunc("/command/stop", h.NotImplementedCommand)
	mux.HandleFunc("/command/hold", h.NotImplementedCommand)
	return Recover(LimitBody(mux))
}
