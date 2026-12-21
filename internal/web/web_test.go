package web_test

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/maveonair/farm/internal/config"
	"github.com/maveonair/farm/internal/instance"
	"github.com/maveonair/farm/internal/reconcile"
	"github.com/maveonair/farm/internal/store"
	"github.com/maveonair/farm/internal/web"
)

// Relative times are rendered against the wall clock. Test data sits far from
// unit boundaries so a slow test run cannot change the rendered text. Future
// times shrink while a test runs, so they must not sit on a boundary either:
// a probe due in exactly one hour renders as "in 60 minutes".
const (
	tenMinutes = 10 * time.Minute
	oneHour    = time.Hour
)

func testPools() []config.Pool {
	return []config.Pool{
		{
			Name:   "ubuntu",
			Scope:  config.Scope{Type: config.ScopeRepository, Owner: "acme", Repository: "app"},
			Labels: []string{"ubuntu-24.04"},
			Instance: config.Instance{
				Image: config.Image{Alias: "farm-ubuntu-24.04"},
			},
			Scaling: config.Scaling{MinIdle: 1, MaxInstances: 4, BootstrapAttemptLimit: 5},
		},
		{Name: "debian", Scope: config.Scope{Type: config.ScopeGlobal}, Scaling: config.Scaling{MaxInstances: 2}},
	}
}

// testStore holds one running ubuntu instance with an event history and one
// open and one resolved incident. Pool "removed" is no longer configured.
func testStore() *fakeStore {
	now := time.Now()
	return &fakeStore{
		pools: []store.PoolData{
			{Pool: "ubuntu", Runtime: store.PoolRuntime{Waiting: 2, ObservedAt: now}, Counts: store.PoolCounts{Bootstrapping: 1, Running: 3}},
			{Pool: "removed", Runtime: store.PoolRuntime{Waiting: 40}},
		},
		instances: []instance.Instance{
			{
				ID: "instance-id", Name: "farm-ubuntu-a", Pool: "ubuntu", State: instance.StateRunning,
				RunnerID: 42, Error: "boom", StateChangedAt: now.Add(-tenMinutes),
				CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("CET", 3600)),
			},
			{ID: "0123456789abcdef", Pool: "debian", State: instance.StateReady, StateChangedAt: now.Add(-oneHour)},
		},
		events: []store.Event{
			{
				InstanceID: "instance-id", InstanceName: "farm-ubuntu-a", Pool: "ubuntu", Kind: store.EventStateChanged,
				FromState: instance.StateReady, ToState: instance.StateRunning, CreatedAt: now.Add(-tenMinutes),
			},
			{
				InstanceID: "instance-id", InstanceName: "farm-ubuntu-a", Pool: "ubuntu", Kind: store.EventStageChanged,
				Stage: reconcile.StageWaitRunner, Message: "<script>alert(1)</script>", CreatedAt: now.Add(-oneHour),
			},
			{InstanceID: "0123456789abcdef", Pool: "debian", Kind: store.EventCreated, CreatedAt: now.Add(-oneHour)},
		},
		incidents: []store.PoolIncident{
			{
				ID: 1, Pool: "ubuntu", Stage: reconcile.StageFetchJobs, Code: reconcile.FailureUnavailable,
				Message: "forgejo down", Occurrences: 2, LastSeenAt: now,
			},
			{
				ID: 2, Pool: "debian", Stage: reconcile.StageDeleteInstance, Code: reconcile.FailureTimeout,
				Message: "incus slow", Occurrences: 1, LastSeenAt: now.Add(-oneHour), ResolvedAt: now,
			},
		},
	}
}

func newHandler(t *testing.T, repository *fakeStore, snapshot reconcile.Snapshot) http.Handler {
	t.Helper()

	return web.New(web.Options{
		Controller:        "primary",
		Version:           "1.2.3",
		ReconcileInterval: time.Minute,
		Pools:             testPools(),
		Store:             repository,
		Monitor:           fakeMonitor{snapshot: snapshot},
	})
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()

	response := httptest.NewRecorder()
	h.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

var (
	tagPattern   = regexp.MustCompile(`<[^>]*>`)
	spacePattern = regexp.MustCompile(`\s+`)
)

// visibleText reduces a page to the text a reader sees, for example
// "<p>3 <b>running</b></p>" becomes "3 running".
func visibleText(t *testing.T, body string) string {
	t.Helper()

	text := tagPattern.ReplaceAllString(body, " ")
	text = html.UnescapeString(text)
	return strings.TrimSpace(spacePattern.ReplaceAllString(text, " "))
}

// assertText checks that each wanted phrase is visible and each absent one is not.
func assertText(t *testing.T, body string, want, absent []string) {
	t.Helper()

	text := visibleText(t, body)
	for _, phrase := range want {
		if !strings.Contains(text, phrase) {
			t.Errorf("page does not show %q\npage: %s", phrase, text)
		}
	}
	for _, phrase := range absent {
		if strings.Contains(text, phrase) {
			t.Errorf("page shows %q", phrase)
		}
	}
}

func TestPages(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		code   int
		want   []string
		absent []string
	}{
		{
			name: "overview sums configured pools only",
			path: "/", code: http.StatusOK,
			want: []string{
				"primary · 1.2.3", "Waiting jobs 2", "Running 3", "Bootstrapping 1",
				"ubuntu 3 running · 0 ready · 2 waiting Capacity 4/4", "debian 0 running · 0 ready · 0 waiting Capacity 0/2",
				"farm-ubuntu-a state changed ubuntu · 10 minutes ago",
			},
			absent: []string{"removed"},
		},
		{
			name: "pools",
			path: "/pools", code: http.StatusOK,
			want: []string{"ubuntu Scope: Repository · acme/app", "2 waiting", "ubuntu-24.04", "debian Scope: Global"},
		},
		{
			name: "pool",
			path: "/pools/ubuntu", code: http.StatusOK,
			want:   []string{"Image farm-ubuntu-24.04", "Minimum idle 1", "Instances Showing 1", "farm-ubuntu-a ubuntu running 42 10 minutes ago"},
			absent: []string{"0123456789ab"},
		},
		{
			name: "unconfigured pool",
			path: "/pools/removed", code: http.StatusNotFound,
			want: []string{"Pool not found."},
		},
		{
			name: "instances",
			path: "/instances", code: http.StatusOK,
			want: []string{"farm-ubuntu-a ubuntu running 42", "0123456789ab debian ready — 1 hour ago"},
		},
		{
			name: "instances by state",
			path: "/instances?state=ready", code: http.StatusOK,
			want: []string{"0123456789ab"}, absent: []string{"farm-ubuntu-a"},
		},
		{
			name: "instances by pool",
			path: "/instances?pool=ubuntu", code: http.StatusOK,
			want: []string{"farm-ubuntu-a"}, absent: []string{"0123456789ab"},
		},
		{
			name: "instances without match",
			path: "/instances?pool=ubuntu&state=cleaning", code: http.StatusOK,
			want: []string{"No matching instances."},
		},
		{
			name: "invalid state",
			path: "/instances?state=bogus", code: http.StatusBadRequest,
			want: []string{"Invalid state."},
		},
		{
			name: "invalid page",
			path: "/instances?page=0", code: http.StatusBadRequest,
			want: []string{"Invalid page."},
		},
		{
			name: "instance",
			path: "/instances/instance-id", code: http.StatusOK,
			want: []string{
				"Instance error boom", "Pool ubuntu", "Stage —", "Runner ID 42", "Created 2026-01-02 02:04:05 UTC",
				"Finished —", "state changed ready → running", "wait runner",
			},
			absent: []string{"debian"},
		},
		{
			name: "unknown instance",
			path: "/instances/missing", code: http.StatusNotFound,
			want: []string{"Instance not found."},
		},
		{
			name: "activity",
			path: "/activity", code: http.StatusOK,
			want: []string{
				"farm-ubuntu-a changed from ready to running ubuntu · 10 minutes ago",
				"farm-ubuntu-a entered the wait runner stage ubuntu · 1 hour ago",
				"0123456789ab was created debian",
			},
		},
		{
			name: "activity by pool",
			path: "/activity?pool=debian", code: http.StatusOK,
			want: []string{"0123456789ab was created"}, absent: []string{"farm-ubuntu-a"},
		},
		{
			name: "open incidents by default",
			path: "/incidents", code: http.StatusOK,
			want:   []string{"ubuntu", "fetch jobs · unavailable forgejo down Open 2 occurrences"},
			absent: []string{"incus slow"},
		},
		{
			name: "resolved incidents",
			path: "/incidents?status=resolved", code: http.StatusOK,
			want:   []string{"delete instance · timeout incus slow Resolved 1 occurrence"},
			absent: []string{"forgejo down"},
		},
		{
			name: "all incidents",
			path: "/incidents?status=all", code: http.StatusOK,
			want: []string{"forgejo down", "incus slow"},
		},
		{
			name: "no incidents for pool",
			path: "/incidents?pool=debian", code: http.StatusOK,
			want: []string{"No open incidents."},
		},
		{
			name: "invalid incident status",
			path: "/incidents?status=bogus", code: http.StatusBadRequest,
			want: []string{"Invalid incident status."},
		},
		{
			name: "unknown page",
			path: "/nope", code: http.StatusNotFound,
			want: []string{"Page not found."},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newHandler(t, testStore(), reconcile.Snapshot{})

			response := get(t, h, test.path)

			if response.Code != test.code {
				t.Fatalf("status = %d, want %d", response.Code, test.code)
			}
			if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Fatalf("content type = %q", got)
			}
			assertText(t, response.Body.String(), test.want, test.absent)
		})
	}
}

func TestPagesEscapeStoredText(t *testing.T) {
	h := newHandler(t, testStore(), reconcile.Snapshot{})

	body := get(t, h, "/activity").Body.String()

	if strings.Contains(body, "<script>alert(1)") {
		t.Fatal("stored text is rendered as markup")
	}
	assertText(t, body, []string{"<script>alert(1)</script>"}, nil)
}

func TestPagesHideStoreErrors(t *testing.T) {
	repository := testStore()
	repository.err = errors.New("disk I/O error")
	h := newHandler(t, repository, reconcile.Snapshot{})

	paths := []string{"/", "/pools", "/pools/ubuntu", "/instances", "/instances/instance-id", "/activity", "/incidents"}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			response := get(t, h, path)

			if response.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d", response.Code)
			}
			if strings.Contains(response.Body.String(), `http-equiv="refresh"`) {
				t.Error("store error page refreshes")
			}
			assertText(t, response.Body.String(), []string{"Unable to load"}, []string{"disk I/O"})
		})
	}
}

func TestReconciliationStatus(t *testing.T) {
	started := time.Now().Add(-tenMinutes)
	tests := []struct {
		name     string
		snapshot reconcile.Snapshot
		health   string
		want     []string
		absent   []string
	}{
		{
			name:     "idle",
			snapshot: reconcile.Snapshot{Phase: reconcile.PhaseIdle, Condition: reconcile.ConditionHealthy},
			health:   "Healthy",
			absent:   []string{"Reconciliation"},
		},
		{
			name:     "first cycle",
			snapshot: reconcile.Snapshot{Phase: reconcile.PhaseRunning, Condition: reconcile.ConditionStarting, StartedAt: started, ActivePools: 1},
			health:   "Reconciling",
			want:     []string{"Initial reconciliation in progress Started 10 minutes ago · 1 active pool"},
		},
		{
			name:     "running",
			snapshot: reconcile.Snapshot{Phase: reconcile.PhaseRunning, Condition: reconcile.ConditionHealthy, StartedAt: started, ActivePools: 2},
			health:   "Reconciling",
			want:     []string{"Reconciliation in progress Started 10 minutes ago · 2 active pools"},
		},
		{
			name:     "degraded",
			snapshot: reconcile.Snapshot{Phase: reconcile.PhaseIdle, Condition: reconcile.ConditionDegraded, ActiveFailures: 2},
			health:   "Unhealthy",
			want:     []string{"Incidents 2", "Reconciliation degraded 2 active reconciliation incidents"},
		},
		{
			name:     "degraded while retrying",
			snapshot: reconcile.Snapshot{Phase: reconcile.PhaseRunning, Condition: reconcile.ConditionDegraded, StartedAt: started, ActivePools: 1, ActiveFailures: 1},
			health:   "Unhealthy",
			want:     []string{"Reconciliation degraded Started 10 minutes ago · 1 active pool · retry in progress"},
		},
		{
			name:     "stalled",
			snapshot: reconcile.Snapshot{Phase: reconcile.PhaseIdle, Condition: reconcile.ConditionStalled},
			health:   "Unhealthy",
			want:     []string{"Reconciliation stalled Reconciliation did not progress within the expected time."},
			absent:   []string{"The active operation exceeded its deadline."},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			h := newHandler(t, testStore(), test.snapshot)

			body := get(t, h, "/").Body.String()

			if !strings.Contains(body, `aria-label="`+test.health+`"`) {
				t.Errorf("health indicator is not labelled %q", test.health)
			}
			assertText(t, body, test.want, test.absent)
		})
	}
}

func TestPoolNotices(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name    string
		runtime store.PoolRuntime
		want    []string
		absent  []string
	}{
		{
			name:    "provisioning paused",
			runtime: store.PoolRuntime{ObservedAt: now, Bootstrap: store.BootstrapState{Attempts: 5, RetryAt: now.Add(2 * oneHour)}},
			want:    []string{"Provisioning paused. 5 unsuccessful starts reached the configured limit. The next probe is in 2 hours."},
		},
		{
			name:    "attempts below limit",
			runtime: store.PoolRuntime{ObservedAt: now, Bootstrap: store.BootstrapState{Attempts: 4, RetryAt: now.Add(oneHour)}},
			absent:  []string{"Provisioning paused"},
		},
		{
			name:    "probe due",
			runtime: store.PoolRuntime{ObservedAt: now, Bootstrap: store.BootstrapState{Attempts: 5, RetryAt: now.Add(-time.Minute)}},
			absent:  []string{"Provisioning paused"},
		},
		{
			name:    "stale queue",
			runtime: store.PoolRuntime{ObservedAt: now.Add(-tenMinutes)},
			want:    []string{"Queue information may be stale. Forgejo was last observed 10 minutes ago."},
		},
		{
			name:    "fresh queue",
			runtime: store.PoolRuntime{ObservedAt: now.Add(-time.Minute)},
			absent:  []string{"stale"},
		},
		{
			name:    "never observed",
			runtime: store.PoolRuntime{},
			want:    []string{"Queue observed Never"},
			absent:  []string{"stale"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := testStore()
			repository.pools = []store.PoolData{{Pool: "ubuntu", Runtime: test.runtime}}
			h := newHandler(t, repository, reconcile.Snapshot{})

			assertText(t, get(t, h, "/pools/ubuntu").Body.String(), test.want, test.absent)
		})
	}
}

func TestPoolIncident(t *testing.T) {
	repository := testStore()
	repository.pools = []store.PoolData{{
		Pool: "ubuntu",
		Incident: &store.PoolIncident{
			Pool: "ubuntu", Stage: reconcile.StageFetchJobs, Code: reconcile.FailureUnauthorized,
			Message: "401 from forgejo", Occurrences: 3, FirstSeenAt: time.Now().Add(-oneHour), LastSeenAt: time.Now().Add(-tenMinutes),
			InstanceID: "instance-id", InstanceName: "farm-ubuntu-a",
		},
	}}
	h := newHandler(t, repository, reconcile.Snapshot{})

	body := get(t, h, "/pools/ubuntu").Body.String()

	assertText(t, body, []string{
		"Reconciliation failed 401 from forgejo unauthorized",
		"Stage fetch jobs First seen 1 hour ago Last seen 10 minutes ago Occurrences 3",
		"Verify the Forgejo token and its permissions.",
		"View farm-ubuntu-a",
	}, nil)
}

// numbered creates count items named prefix-01, prefix-02, and so on.
func numbered[T any](count int, prefix string, item func(name string) T) []T {
	items := make([]T, 0, count)
	for i := 1; i <= count; i++ {
		items = append(items, item(fmt.Sprintf("%s-%02d", prefix, i)))
	}
	return items
}

func runners(count int) []instance.Instance {
	return numbered(count, "runner", func(name string) instance.Instance {
		return instance.Instance{ID: name, Name: name, Pool: "ubuntu", State: instance.StateRunning}
	})
}

func TestPagination(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		seed   func(*fakeStore)
		want   []string
		absent []string
		links  []string
		dead   []string
	}{
		{
			name:   "first page links to the next",
			path:   "/instances",
			seed:   func(s *fakeStore) { s.instances = runners(26) },
			want:   []string{"runner-01", "runner-25", "Page 1"},
			absent: []string{"runner-26"},
			links:  []string{`href="?page=2"`},
			dead:   []string{"Previous"},
		},
		{
			name:   "last page keeps filters",
			path:   "/instances?pool=ubuntu&page=2",
			seed:   func(s *fakeStore) { s.instances = runners(30) },
			want:   []string{"runner-26", "runner-30", "Page 2"},
			absent: []string{"runner-25"},
			links:  []string{`href="?pool=ubuntu"`},
			dead:   []string{"Next"},
		},
		{
			name:   "single page has no pager",
			path:   "/instances",
			seed:   func(s *fakeStore) { s.instances = runners(25) },
			want:   []string{"runner-25"},
			absent: []string{"Page 1"},
		},
		{
			name:   "pool pages hold ten instances",
			path:   "/pools/ubuntu?page=2",
			seed:   func(s *fakeStore) { s.instances = runners(15) },
			want:   []string{"runner-11", "runner-15", "Showing 5"},
			absent: []string{"runner-10"},
			links:  []string{`href="?"`},
		},
		{
			name: "instance lifecycle",
			path: "/instances/runner-01?page=2",
			seed: func(s *fakeStore) {
				s.instances = runners(1)
				s.events = numbered(30, "step", func(name string) store.Event {
					return store.Event{InstanceID: "runner-01", Pool: "ubuntu", Kind: store.EventStageChanged, Message: name}
				})
			},
			want:   []string{"step-26", "step-30"},
			absent: []string{"step-25"},
			links:  []string{`href="?"`},
		},
		{
			name: "incidents keep status",
			path: "/incidents?status=all",
			seed: func(s *fakeStore) {
				s.incidents = numbered(26, "failure", func(name string) store.PoolIncident {
					return store.PoolIncident{Pool: "ubuntu", Message: name}
				})
			},
			want:   []string{"failure-25"},
			absent: []string{"failure-26"},
			links:  []string{`href="?page=2&amp;status=all"`},
		},
		{
			name: "activity",
			path: "/activity?page=2",
			seed: func(s *fakeStore) {
				s.events = numbered(26, "event", func(name string) store.Event {
					return store.Event{InstanceID: name, InstanceName: name, Pool: "ubuntu", Kind: store.EventCreated}
				})
			},
			want:   []string{"event-26"},
			absent: []string{"event-25"},
			links:  []string{`href="?"`},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := testStore()
			test.seed(repository)
			h := newHandler(t, repository, reconcile.Snapshot{})

			body := get(t, h, test.path).Body.String()

			assertText(t, body, test.want, test.absent)
			for _, link := range test.links {
				if !strings.Contains(body, link) {
					t.Errorf("page has no link %s", link)
				}
			}
			for _, label := range test.dead {
				if strings.Contains(body, `aria-label="`+label+` page"`) {
					t.Errorf("%s is a link, want it disabled", label)
				}
			}
		})
	}
}

func TestFilterForms(t *testing.T) {
	tests := []struct {
		path string
		want []string
	}{
		{"/instances?pool=debian&state=ready", []string{
			`action="/instances"`, `name="pool"`, `<option value="debian" selected>`,
			`name="state"`, `<option value="ready" selected>`,
		}},
		{"/activity?pool=ubuntu", []string{`action="/activity"`, `<option value="ubuntu" selected>`}},
		{"/incidents?status=resolved", []string{`action="/incidents"`, `name="status"`, `<option value="resolved" selected>`}},
		{"/instances?pool=removed", []string{`<option value="removed" selected>removed</option>`, "historical runner"}},
		{"/activity?pool=removed", []string{`<option value="removed" selected>removed</option>`, "historical runner"}},
		{"/incidents?pool=removed", []string{`<option value="removed" selected>removed</option>`, "historical failure"}},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			repository := testStore()
			repository.instances = append(repository.instances, instance.Instance{ID: "old", Name: "historical runner", Pool: "removed"})
			repository.events = append(repository.events, store.Event{InstanceID: "old", InstanceName: "historical runner", Pool: "removed", Kind: store.EventCreated})
			repository.incidents = append(repository.incidents, store.PoolIncident{Pool: "removed", Message: "historical failure"})
			h := newHandler(t, repository, reconcile.Snapshot{})

			body := get(t, h, test.path).Body.String()

			for _, want := range append(test.want, `src="/static/filters.js"`) {
				if !strings.Contains(body, want) {
					t.Errorf("page does not contain %s", want)
				}
			}
		})
	}
}

func TestLivePagesRefresh(t *testing.T) {
	tests := []struct {
		path string
		code int
	}{
		{"/", http.StatusOK},
		{"/pools", http.StatusOK},
		{"/instances", http.StatusOK},
		{"/activity", http.StatusOK},
		{"/incidents", http.StatusOK},
		{"/pools/ubuntu?page=2", http.StatusOK},
		{"/instances/instance-id", http.StatusOK},
		{"/instances?page=0", http.StatusBadRequest},
		{"/instances/missing", http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			h := newHandler(t, testStore(), reconcile.Snapshot{})

			response := get(t, h, test.path)
			if response.Code != test.code {
				t.Fatalf("status = %d, want %d", response.Code, test.code)
			}

			body := response.Body.String()
			if test.code == http.StatusOK {
				if !strings.Contains(body, `<meta http-equiv="refresh" content="15">`) {
					t.Error("page does not refresh after 15 seconds")
				}
			} else if strings.Contains(body, `http-equiv="refresh"`) {
				t.Error("error page refreshes")
			}
		})
	}
}

func TestStaticAssets(t *testing.T) {
	tests := []struct {
		path        string
		contentType string
	}{
		{"/static/styles.css", "text/css; charset=utf-8"},
		{"/static/filters.js", "text/javascript; charset=utf-8"},
		{"/static/refresh.js", "text/javascript; charset=utf-8"},
		{"/static/farm.svg", "image/svg+xml"},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			h := newHandler(t, testStore(), reconcile.Snapshot{})

			response := get(t, h, test.path)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d", response.Code)
			}
			if got := response.Header().Get("Content-Type"); got != test.contentType {
				t.Fatalf("content type = %q, want %q", got, test.contentType)
			}
			if response.Header().Get("Cache-Control") == "" {
				t.Fatal("static asset is not cacheable")
			}
		})
	}
}
