package web

import (
	"time"

	"github.com/maveonair/farm/internal/config"
	"github.com/maveonair/farm/internal/reconcile"
	"github.com/maveonair/farm/internal/store"
)

const minStaleAge = 30 * time.Second

// status is the controller state shown in the header of every page.
type status struct {
	Controller string
	Version    string
	Dot        string
	Health     string
	Failures   int
}

func newStatus(options Options, snapshot reconcile.Snapshot) status {
	result := status{
		Controller: options.Controller,
		Version:    options.Version,
		Dot:        dotHealthy,
		Health:     "Healthy",
		Failures:   snapshot.ActiveFailures,
	}

	switch {
	case snapshot.Condition == reconcile.ConditionDegraded || snapshot.Condition == reconcile.ConditionStalled:
		result.Dot, result.Health = dotFailing, "Unhealthy"
	case snapshot.Phase == reconcile.PhaseRunning || snapshot.Condition == reconcile.ConditionStarting:
		result.Dot, result.Health = dotBusy, "Reconciling"
	}
	return result
}

// notice is a highlighted message box.
type notice struct {
	Class  string
	Title  string
	Detail string
}

// reconcileNotice describes an active or unhealthy reconciliation, or returns nil when idle and healthy.
func reconcileNotice(snapshot reconcile.Snapshot, now time.Time) *notice {
	degraded := snapshot.Condition == reconcile.ConditionDegraded
	stalled := snapshot.Condition == reconcile.ConditionStalled
	running := snapshot.Phase == reconcile.PhaseRunning
	if !running && !degraded && !stalled {
		return nil
	}

	result := &notice{Class: noticeInfo, Title: "Reconciliation in progress"}
	switch {
	case stalled:
		result.Class, result.Title = noticeDanger, "Reconciliation stalled"
	case degraded:
		result.Class, result.Title = noticeDanger, "Reconciliation degraded"
	case snapshot.Condition == reconcile.ConditionStarting:
		result.Title = "Initial reconciliation in progress"
	}

	switch {
	case running:
		result.Detail = "Started " + relative(now, snapshot.StartedAt) + " · " +
			plural(snapshot.ActivePools, "active pool", "active pools")
		if degraded {
			result.Detail += " · retry in progress"
		}
	case degraded:
		result.Detail = plural(snapshot.ActiveFailures, "active reconciliation incident", "active reconciliation incidents")
	default:
		result.Detail = "The active operation exceeded its deadline."
	}
	return result
}

type capacity struct {
	Waiting       int
	Bootstrapping int
	Ready         int
	Running       int
	Cleaning      int
	Maximum       int
}

// Used counts every instance that occupies a slot.
func (c capacity) Used() int {
	return c.Bootstrapping + c.Ready + c.Running + c.Cleaning
}

type poolView struct {
	Name            string
	Scope           string
	Labels          []string
	Image           string
	MinIdle         int
	MaxProvisioning int
	StartupTimeout  string
	IdleTimeout     string
	MaxLifetime     string
	Capacity        capacity
	Runtime         store.PoolRuntime
	Attempts        int
	AttemptLimit    int
	Paused          bool
	RetryAt         time.Time
	Stale           bool
	Incident        *store.PoolIncident
}

func newPoolView(pool config.Pool, data store.PoolData, interval time.Duration, now time.Time) poolView {
	image := pool.Instance.Image.Alias
	if image == "" {
		image = pool.Instance.Image.Fingerprint
	}

	bootstrap := data.Runtime.Bootstrap
	paused := bootstrap.Attempts >= pool.Scaling.BootstrapAttemptLimit &&
		!bootstrap.RetryAt.IsZero() && now.Before(bootstrap.RetryAt)
	observed := data.Runtime.ObservedAt

	return poolView{
		Name:            pool.Name,
		Scope:           scopeName(pool.Scope),
		Labels:          pool.Labels,
		Image:           image,
		MinIdle:         pool.Scaling.MinIdle,
		MaxProvisioning: pool.Scaling.MaxProvisioning,
		StartupTimeout:  pool.Scaling.StartupTimeout.String(),
		IdleTimeout:     pool.Scaling.IdleTimeout.String(),
		MaxLifetime:     pool.Scaling.MaxLifetime.String(),
		Capacity: capacity{
			Waiting:       data.Runtime.Waiting,
			Bootstrapping: data.Counts.Bootstrapping,
			Ready:         data.Counts.Ready,
			Running:       data.Counts.Running,
			Cleaning:      data.Counts.Cleaning,
			Maximum:       pool.Scaling.MaxInstances,
		},
		Runtime:      data.Runtime,
		Attempts:     bootstrap.Attempts,
		AttemptLimit: pool.Scaling.BootstrapAttemptLimit,
		Paused:       paused,
		RetryAt:      bootstrap.RetryAt,
		Stale:        !observed.IsZero() && now.Sub(observed) > staleAge(interval),
		Incident:     data.Incident,
	}
}

// staleAge is how old a queue observation may get before the UI warns about it.
func staleAge(interval time.Duration) time.Duration {
	return max(3*interval, minStaleAge)
}

// poolViews returns configured pools in configuration order, merged with stored runtime data.
func poolViews(pools []config.Pool, data []store.PoolData, interval time.Duration, now time.Time) []poolView {
	byName := make(map[string]store.PoolData, len(data))
	for _, item := range data {
		byName[item.Pool] = item
	}

	views := make([]poolView, 0, len(pools))
	for _, pool := range pools {
		views = append(views, newPoolView(pool, byName[pool.Name], interval, now))
	}
	return views
}

// totals sums capacity across pool views.
func totals(pools []poolView) capacity {
	var sum capacity
	for _, pool := range pools {
		sum.Waiting += pool.Capacity.Waiting
		sum.Bootstrapping += pool.Capacity.Bootstrapping
		sum.Ready += pool.Capacity.Ready
		sum.Running += pool.Capacity.Running
		sum.Cleaning += pool.Capacity.Cleaning
		sum.Maximum += pool.Capacity.Maximum
	}
	return sum
}
