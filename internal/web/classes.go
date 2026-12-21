package web

import (
	"slices"

	"github.com/maveonair/farm/internal/instance"
	"github.com/maveonair/farm/internal/store"
)

// CSS classes chosen at runtime. They are defined in static/styles.css.
const (
	dotHealthy = "status-healthy"
	dotBusy    = "status-busy"
	dotFailing = "status-failing"

	noticeInfo   = "notice-info"
	noticeDanger = "notice-danger"
)

func stateClass(state instance.State) string {
	if slices.Contains(states(), state) {
		return "state-" + string(state)
	}
	return "state-finished"
}

func runtimeClass(state store.RuntimeState) string {
	switch state {
	case store.RuntimeFailed:
		return "badge-failed"
	case store.RuntimeRunning:
		return "badge-running"
	default:
		return "badge-succeeded"
	}
}
