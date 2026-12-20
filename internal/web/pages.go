package web

import (
	"database/sql"
	"errors"
	"net/http"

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

	page := h.view("Overview", sectionOverview, liveRefresh, nil)
	pools := poolViews(h.options.Pools, data, h.options.ReconcileInterval, page.Now)
	page.Data = struct {
		Notice *notice
		Totals capacity
		Pools  []poolView
		Events []store.Event
	}{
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

	page := h.view("Pools", sectionPools, liveRefresh, nil)
	page.Data = poolViews(h.options.Pools, data, h.options.ReconcileInterval, page.Now)
	h.render(w, r, http.StatusOK, "pools", page)
}

func (h *Handler) pool(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	index := h.poolIndex(name)
	if index < 0 {
		h.fail(w, r, http.StatusNotFound, "Pool not found.")
		return
	}

	values := r.URL.Query()
	query, err := parsePage(values, poolPageSize)
	if err != nil {
		h.fail(w, r, http.StatusBadRequest, "Invalid page.")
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

	page := h.view(name, sectionPools, noRefresh, nil)
	views := poolViews(h.options.Pools[index:index+1], data, h.options.ReconcileInterval, page.Now)
	page.Data = struct {
		Pool      poolView
		Instances []instance.Instance
		Pager     pager
	}{Pool: views[0], Instances: instances, Pager: pages}
	h.render(w, r, http.StatusOK, "pool", page)
}

func (h *Handler) poolIndex(name string) int {
	for index, pool := range h.options.Pools {
		if pool.Name == name {
			return index
		}
	}
	return -1
}

func (h *Handler) poolNames() []string {
	names := make([]string, 0, len(h.options.Pools))
	for _, pool := range h.options.Pools {
		names = append(names, pool.Name)
	}
	return names
}

func (h *Handler) instances(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, err := parsePage(values, defaultPageSize)
	if err != nil {
		h.fail(w, r, http.StatusBadRequest, "Invalid page.")
		return
	}

	state := instance.State(values.Get("state"))
	if state != "" && !validState(state) {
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

	page := h.view("Instances", sectionInstances, liveRefresh, nil)
	page.Data = struct {
		PoolNames []string
		States    []instance.State
		Pool      string
		State     instance.State
		Instances []instance.Instance
		Pager     pager
	}{
		PoolNames: h.poolNames(), States: states(), Pool: pool, State: state,
		Instances: instances, Pager: pages,
	}
	h.render(w, r, http.StatusOK, "instances", page)
}

func (h *Handler) instance(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, err := parsePage(values, defaultPageSize)
	if err != nil {
		h.fail(w, r, http.StatusBadRequest, "Invalid page.")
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

	page := h.view(item.Name, sectionInstances, noRefresh, nil)
	page.Data = struct {
		Instance instance.Instance
		Events   []store.Event
		Pager    pager
	}{Instance: item, Events: events, Pager: pages}
	h.render(w, r, http.StatusOK, "instance", page)
}

func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, err := parsePage(values, defaultPageSize)
	if err != nil {
		h.fail(w, r, http.StatusBadRequest, "Invalid page.")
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

	page := h.view("Activity", sectionActivity, liveRefresh, nil)
	page.Data = struct {
		PoolNames []string
		Pool      string
		Events    []store.Event
		Pager     pager
	}{PoolNames: h.poolNames(), Pool: pool, Events: events, Pager: pages}
	h.render(w, r, http.StatusOK, "activity", page)
}

func (h *Handler) incidents(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	query, err := parsePage(values, defaultPageSize)
	if err != nil {
		h.fail(w, r, http.StatusBadRequest, "Invalid page.")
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

	page := h.view("Incidents", sectionIncidents, liveRefresh, nil)
	page.Data = struct {
		PoolNames []string
		Pool      string
		Status    incidentStatus
		Incidents []store.PoolIncident
		Pager     pager
	}{PoolNames: h.poolNames(), Pool: pool, Status: status, Incidents: incidents, Pager: pages}
	h.render(w, r, http.StatusOK, "incidents", page)
}
