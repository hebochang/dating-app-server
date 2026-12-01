package health

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/99xiangqin/dating-app-server/internal/platform/config"
)

type Server struct {
	HTTP     *http.Server
	Draining atomic.Bool
	Check    func(context.Context) error
	Name     string
}

func New(c config.Config, check func(context.Context) error) *Server {
	s := &Server{Check: check, Name: c.Name}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, map[string]any{"status": "alive", "service": s.Name})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if s.Draining.Load() {
			respond(w, http.StatusServiceUnavailable, map[string]string{"status": "draining"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.Check(ctx); err != nil {
			respond(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		respond(w, http.StatusOK, map[string]any{"status": "ready", "service": s.Name, "business_implemented": false})
	})
	s.HTTP = &http.Server{Addr: net.JoinHostPort(c.Management.Host, strconv.Itoa(c.Management.Port)), Handler: mux, ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	return s
}

func respond(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
