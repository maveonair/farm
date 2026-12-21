package web

import (
	"bytes"
	"html/template"
	"net/http"
	"time"

	"github.com/maveonair/farm/internal/reconcile"
)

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

func (h *Handler) view(title string, current section, mode refresh) view {
	now := time.Now()
	snapshot := h.options.Monitor.Snapshot(now)
	return view{
		Title:    title,
		Section:  current,
		Refresh:  mode,
		Now:      now,
		Status:   newStatus(h.options.Controller, h.options.Version, snapshot),
		snapshot: snapshot,
	}
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, code int, name string, data view) {
	var body bytes.Buffer
	if err := h.pages[name].ExecuteTemplate(&body, "layout", data); err != nil {
		h.options.Logger.ErrorContext(r.Context(), "render page", "page", name, "error", err)
		http.Error(w, "render page", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if _, err := body.WriteTo(w); err != nil {
		h.options.Logger.DebugContext(r.Context(), "write page", "error", err)
	}
}

// fail renders an error page. Detailed causes go to the log, never to the page.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, code int, message string) {
	page := h.view(http.StatusText(code), "", noRefresh)
	page.Data = message
	h.render(w, r, code, "error", page)
}

// failStore logs a storage error and renders a generic failure.
func (h *Handler) failStore(w http.ResponseWriter, r *http.Request, action string, err error) {
	h.options.Logger.ErrorContext(r.Context(), action, "error", err)
	h.fail(w, r, http.StatusInternalServerError, "Unable to "+action+".")
}
