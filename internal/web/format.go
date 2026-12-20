package web

import (
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/maveonair/farm/internal/config"
	"github.com/maveonair/farm/internal/instance"
	"github.com/maveonair/farm/internal/reconcile"
	"github.com/maveonair/farm/internal/store"
)

const (
	shortIDLength = 12
	exactLayout   = "2006-01-02 15:04:05 UTC"
	placeholder   = "—"
)

func funcs() template.FuncMap {
	return template.FuncMap{
		"exact":        exact,
		"relative":     relative,
		"label":        label,
		"instance":     instanceLabel,
		"plural":       plural,
		"hint":         incidentHint,
		"eventText":    eventText,
		"stateClass":   stateClass,
		"runtimeClass": runtimeClass,
	}
}

// instanceLabel prefers the readable name and falls back to a short ID.
func instanceLabel(id, name string) string {
	if name != "" {
		return name
	}
	if id == "" {
		return "Unknown instance"
	}
	if len(id) > shortIDLength {
		return id[:shortIDLength]
	}
	return id
}

func exact(value time.Time) string {
	if value.IsZero() {
		return placeholder
	}
	return value.UTC().Format(exactLayout)
}

// relative describes value against now, for example "3 minutes ago" or "in 2 hours".
func relative(now, value time.Time) string {
	if value.IsZero() {
		return "Never"
	}

	units := []struct {
		size time.Duration
		name string
	}{
		{24 * time.Hour, "day"},
		{time.Hour, "hour"},
		{time.Minute, "minute"},
		{time.Second, "second"},
	}

	diff := value.Sub(now)
	for _, unit := range units {
		if diff.Abs() < unit.size && unit.size != time.Second {
			continue
		}

		count := int(math.Round(float64(diff) / float64(unit.size)))
		if count == 0 {
			return "now"
		}

		text := plural(abs(count), unit.name, unit.name+"s")
		if count < 0 {
			return text + " ago"
		}
		return "in " + text
	}
	return "now"
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// plural renders "1 pool" or "3 pools".
func plural(count int, singular, many string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}
	return fmt.Sprintf("%d %s", count, many)
}

// label turns lifecycle identifiers such as "wait_runner" into "wait runner".
func label(value any) string {
	text := fmt.Sprint(value)
	if text == "" {
		return placeholder
	}
	return strings.ReplaceAll(text, "_", " ")
}

func scopeName(scope config.Scope) string {
	kind := string(scope.Type)
	if kind != "" {
		kind = strings.ToUpper(kind[:1]) + kind[1:]
	}

	if scope.Type == config.ScopeRepository && scope.Owner != "" && scope.Repository != "" {
		return kind + " · " + scope.Owner + "/" + scope.Repository
	}
	if scope.Type == config.ScopeOrganization && scope.Owner != "" {
		return kind + " · " + scope.Owner
	}
	return kind
}

func incidentHint(code reconcile.FailureCode) string {
	switch code {
	case reconcile.FailureUnauthorized:
		return "Verify the Forgejo token and its permissions."
	case reconcile.FailureForbidden:
		return "Verify that FARM can administer runners in this scope."
	case reconcile.FailureTimeout:
		return "Check service connectivity and the configured timeout."
	case reconcile.FailureUnavailable:
		return "Check Forgejo or Incus availability."
	case reconcile.FailureNotFound:
		return "A resource disappeared during reconciliation."
	case reconcile.FailureDatabase:
		return "Inspect database storage and FARM logs."
	case reconcile.FailureInterrupted:
		return "The controller stopped before reconciliation finished."
	default:
		return ""
	}
}

// eventText summarizes an event as a sentence fragment following the instance name.
func eventText(event store.Event) string {
	switch event.Kind {
	case store.EventCreated:
		return "was created"
	case store.EventRegistered:
		return "registered its runner"
	case store.EventStageChanged:
		return "entered the " + label(event.Stage) + " stage"
	case store.EventStateChanged:
		return "changed from " + label(event.FromState) + " to " + label(event.ToState)
	case store.EventRetryScheduled:
		return "scheduled a retry"
	default:
		return label(event.Kind)
	}
}

func validState(state instance.State) bool {
	switch state {
	case instance.StateBootstrapping, instance.StateReady, instance.StateRunning, instance.StateCleaning, instance.StateFinished:
		return true
	default:
		return false
	}
}

func states() []instance.State {
	return []instance.State{
		instance.StateBootstrapping, instance.StateReady, instance.StateRunning,
		instance.StateCleaning, instance.StateFinished,
	}
}
