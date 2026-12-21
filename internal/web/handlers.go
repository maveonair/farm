package web

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/maveonair/farm/internal/config"
	"github.com/maveonair/farm/internal/instance"
	"github.com/maveonair/farm/internal/store"
)

const overviewEventLimit = 8

// incidentStatus filters incidents by resolution.
type incidentStatus string

const (
	incidentsOpen     incidentStatus = "open"
	incidentsResolved incidentStatus = "resolved"
	incidentsAll      incidentStatus = "all"
)

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	data, err := h.options.Store.ListPoolData(r.Context())
	if err != nil {
		h.failStore(w, r, "load overview", err)
		return
	}

	events, err := h.options.Store.ListEvents(r.Context(), store.EventFilter{Limit: overviewEventLimit})
	if err != nil {
		h.failStore(w, r, "load overview", err)
		return
	}

	page := h.view("Overview", sectionOverview, liveRefresh)
	pools := h.poolViews(data, page.Now)
	page.Data = overviewData{
		Notice: reconcileNotice(page.snapshot, page.Now),
		Totals: totals(pools),
		Pools:  pools,
		Events: events,
	}
	h.render(w, r, http.StatusOK, "overview", page)
}

func (h *Handler) pools(w http.ResponseWriter, r *http.Request) {
	data, err := h.options.Store.ListPoolData(r.Context())
	if err != nil {
		h.failStore(w, r, "load pools", err)
		return
	}

	page := h.view("Pools", sectionPools, liveRefresh)
	page.Data = h.poolViews(data, page.Now)
	h.render(w, r, http.StatusOK, "pools", page)
}

func (h *Handler) pool(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	pool, ok := h.findPool(name)
	if !ok {
		h.fail(w, r, http.StatusNotFound, "Pool not found.")
		return
	}

	values := r.URL.Query()
	query, ok := h.pagination(w, r, values, poolPageSize)
	if !ok {
		return
	}

	data, err := h.options.Store.ListPoolData(r.Context())
	if err != nil {
		h.failStore(w, r, "load pool", err)
		return
	}

	instances, err := h.options.Store.ListInstances(r.Context(), store.InstanceFilter{
		Pool: name, Limit: query.limit(), Offset: query.offset(),
	})
	if err != nil {
		h.failStore(w, r, "load pool", err)
		return
	}
	instances, pages := paginate(instances, query, values)

	var stored store.PoolData
	for _, item := range data {
		if item.Pool == name {
			stored = item
			break
		}
	}

	page := h.view(name, sectionPools, noRefresh)
	page.Data = poolData{
		Pool:      newPoolView(pool, stored, h.options.ReconcileInterval, page.Now),
		Instances: instances,
		Pager:     pages,
	}
	h.render(w, r, http.StatusOK, "pool", page)
}

func (h *Handler) findPool(name string) (config.Pool, bool) {
	for _, pool := range h.options.Pools {
		if pool.Name == name {
			return pool, true
		}
	}
	return config.Pool{}, false
}

func (h *Handler) poolNames(selected string) []string {
	names := make([]string, 0, len(h.options.Pools))
	for _, pool := range h.options.Pools {
		names = append(names, pool.Name)
	}
	// Keep a bookmarked filter visible after its pool is removed.
	if selected != "" && !slices.Contains(names, selected) {
		names = append(names, selected)
	}
	return names
}

func states() []instance.State {
	return []instance.State{
		instance.StateBootstrapping, instance.StateReady, instance.StateRunning,
		instance.StateCleaning, instance.StateFinished,
	}
}

func (h *Handler) instances(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, ok := h.pagination(w, r, values, defaultPageSize)
	if !ok {
		return
	}

	state := instance.State(values.Get("state"))
	choices := states()
	if state != "" && !slices.Contains(choices, state) {
		h.fail(w, r, http.StatusBadRequest, "Invalid state.")
		return
	}

	pool := values.Get("pool")
	instances, err := h.options.Store.ListInstances(r.Context(), store.InstanceFilter{
		Pool: pool, State: state, Limit: query.limit(), Offset: query.offset(),
	})
	if err != nil {
		h.failStore(w, r, "load instances", err)
		return
	}
	instances, pages := paginate(instances, query, values)

	page := h.view("Instances", sectionInstances, liveRefresh)
	page.Data = instancesData{
		PoolNames: h.poolNames(pool), States: choices, Pool: pool, State: state,
		Instances: instances, Pager: pages,
	}
	h.render(w, r, http.StatusOK, "instances", page)
}

func (h *Handler) instance(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, ok := h.pagination(w, r, values, defaultPageSize)
	if !ok {
		return
	}

	id := r.PathValue("id")
	item, err := h.options.Store.Get(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		h.fail(w, r, http.StatusNotFound, "Instance not found.")
		return
	}
	if err != nil {
		h.failStore(w, r, "load instance", err)
		return
	}

	events, err := h.options.Store.ListEvents(r.Context(), store.EventFilter{
		InstanceID: id, Limit: query.limit(), Offset: query.offset(),
	})
	if err != nil {
		h.failStore(w, r, "load instance", err)
		return
	}
	events, pages := paginate(events, query, values)

	page := h.view(item.Name, sectionInstances, noRefresh)
	page.Data = instanceData{Instance: item, Events: events, Pager: pages}
	h.render(w, r, http.StatusOK, "instance", page)
}

func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, ok := h.pagination(w, r, values, defaultPageSize)
	if !ok {
		return
	}

	pool := values.Get("pool")
	events, err := h.options.Store.ListEvents(r.Context(), store.EventFilter{
		Pool: pool, Limit: query.limit(), Offset: query.offset(),
	})
	if err != nil {
		h.failStore(w, r, "load activity", err)
		return
	}
	events, pages := paginate(events, query, values)

	page := h.view("Activity", sectionActivity, liveRefresh)
	page.Data = activityData{PoolNames: h.poolNames(pool), Pool: pool, Events: events, Pager: pages}
	h.render(w, r, http.StatusOK, "activity", page)
}

func (h *Handler) incidents(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, ok := h.pagination(w, r, values, defaultPageSize)
	if !ok {
		return
	}

	status := incidentStatus(values.Get("status"))
	if status == "" {
		status = incidentsOpen
	}

	var open *bool
	switch status {
	case incidentsOpen:
		open = new(true)
	case incidentsResolved:
		open = new(false)
	case incidentsAll:
	default:
		h.fail(w, r, http.StatusBadRequest, "Invalid incident status.")
		return
	}

	pool := values.Get("pool")
	incidents, err := h.options.Store.ListIncidents(r.Context(), store.IncidentFilter{
		Pool: pool, Open: open, Limit: query.limit(), Offset: query.offset(),
	})
	if err != nil {
		h.failStore(w, r, "load incidents", err)
		return
	}
	incidents, pages := paginate(incidents, query, values)

	page := h.view("Incidents", sectionIncidents, liveRefresh)
	page.Data = incidentsData{PoolNames: h.poolNames(pool), Pool: pool, Status: status, Incidents: incidents, Pager: pages}
	h.render(w, r, http.StatusOK, "incidents", page)
}
