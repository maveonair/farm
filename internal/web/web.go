// Package web renders the operations dashboard as server-side HTML.
package web

import (
	"context"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/maveonair/farm/internal/config"
	"github.com/maveonair/farm/internal/instance"
	"github.com/maveonair/farm/internal/reconcile"
	"github.com/maveonair/farm/internal/store"
)

//go:embed templates static
var assets embed.FS

const staticCache = "public, max-age=300"

type reader interface {
	Get(context.Context, string) (instance.Instance, error)
	ListInstances(context.Context, store.InstanceFilter) ([]instance.Instance, error)
	ListEvents(context.Context, store.EventFilter) ([]store.Event, error)
	ListPoolData(context.Context) ([]store.PoolData, error)
	ListIncidents(context.Context, store.IncidentFilter) ([]store.PoolIncident, error)
}

type monitor interface {
	Snapshot(time.Time) reconcile.Snapshot
}

// Options configures the dashboard. Store and Monitor are required.
type Options struct {
	Controller        string
	Version           string
	ReconcileInterval time.Duration
	Pools             []config.Pool
	Store             reader
	Monitor           monitor
	// Logger defaults to discarding output.
	Logger *slog.Logger
}

// Handler serves dashboard pages and their static assets.
type Handler struct {
	options Options
	pages   map[string]*template.Template
	mux     *http.ServeMux
}

// New parses the embedded templates. Parsing only fails on a broken build.
func New(options Options) *Handler {
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}

	h := &Handler{
		options: options,
		pages:   parsePages(),
		mux:     http.NewServeMux(),
	}

	static, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err)
	}
	files := http.FileServerFS(static)

	h.mux.Handle("GET /static/", http.StripPrefix("/static", cached(files)))
	h.mux.HandleFunc("GET /{$}", h.overview)
	h.mux.HandleFunc("GET /pools", h.pools)
	h.mux.HandleFunc("GET /pools/{name}", h.pool)
	h.mux.HandleFunc("GET /instances", h.instances)
	h.mux.HandleFunc("GET /instances/{id}", h.instance)
	h.mux.HandleFunc("GET /activity", h.activity)
	h.mux.HandleFunc("GET /incidents", h.incidents)
	h.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h.fail(w, r, http.StatusNotFound, "Page not found.")
	})
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func cached(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", staticCache)
		next.ServeHTTP(w, r)
	})
}
