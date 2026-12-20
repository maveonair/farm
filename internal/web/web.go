// Package web renders the operations dashboard as server-side HTML.
package web

import (
	"bytes"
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
	logger  *slog.Logger
	pages   map[string]*template.Template
	mux     *http.ServeMux
}

// New parses the embedded templates. Parsing only fails on a broken build.
func New(options Options) *Handler {
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	h := &Handler{
		options: options,
		logger:  logger,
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

// parsePages parses each page template together with the layout and partials.
func parsePages() map[string]*template.Template {
	names := []string{"overview", "pools", "pool", "instances", "instance", "activity", "incidents", "error"}
	base := template.Must(template.New("").Funcs(funcs()).ParseFS(assets, "templates/layout.html", "templates/partials.html"))

	pages := make(map[string]*template.Template, len(names))
	for _, name := range names {
		clone := template.Must(base.Clone())
		pages[name] = template.Must(clone.ParseFS(assets, "templates/"+name+".html"))
	}
	return pages
}

// section names the navigation entry a page belongs to.
type section string

const (
	sectionOverview  section = "overview"
	sectionPools     section = "pools"
	sectionInstances section = "instances"
	sectionActivity  section = "activity"
	sectionIncidents section = "incidents"
)

// refresh controls whether a page reloads itself to show live data.
type refresh bool

const (
	liveRefresh refresh = true
	noRefresh   refresh = false
)

// view is the data passed to the layout template.
type view struct {
	Title   string
	Section section
	Refresh refresh
	Now     time.Time
	Status  status
	Data    any

	snapshot reconcile.Snapshot
}

func (h *Handler) view(title string, current section, mode refresh, data any) view {
	now := time.Now()
	snapshot := h.options.Monitor.Snapshot(now)
	return view{
		Title:    title,
		Section:  current,
		Refresh:  mode,
		Now:      now,
		Status:   newStatus(h.options, snapshot),
		Data:     data,
		snapshot: snapshot,
	}
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, code int, name string, data view) {
	var body bytes.Buffer
	if err := h.pages[name].ExecuteTemplate(&body, "layout", data); err != nil {
		h.logger.ErrorContext(r.Context(), "render page", "page", name, "error", err)
		http.Error(w, "render page", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if _, err := body.WriteTo(w); err != nil {
		h.logger.DebugContext(r.Context(), "write page", "error", err)
	}
}

// fail renders an error page. Detailed causes go to the log, never to the page.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, code int, message string) {
	h.render(w, r, code, "error", h.view(http.StatusText(code), "", noRefresh, message))
}

// failStore logs a storage error and renders a generic failure.
func (h *Handler) failStore(w http.ResponseWriter, r *http.Request, action string, err error) {
	h.logger.ErrorContext(r.Context(), action, "error", err)
	h.fail(w, r, http.StatusInternalServerError, "Unable to "+action+".")
}
