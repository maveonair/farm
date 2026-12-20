package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	monitor := &Monitor{}
	server := New("", monitor)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	server.http.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}

	response = httptest.NewRecorder()
	server.http.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestHealthAllowsRunningReconciliation(t *testing.T) {
	monitor := &Monitor{}
	now := time.Now()
	monitor.Configure([]string{"ubuntu"}, time.Minute)
	monitor.PoolStart("ubuntu", now.Add(-time.Minute), now.Add(time.Minute))
	server := New("", monitor)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	server.http.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestHealthRejectsDegradedReconciliation(t *testing.T) {
	monitor := &Monitor{}
	now := time.Now()
	monitor.Configure([]string{"ubuntu"}, time.Minute)
	monitor.PoolStart("ubuntu", now, now.Add(time.Minute))
	monitor.PoolFailure("ubuntu", "fetch_jobs", "unavailable", now)
	server := New("", monitor)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	server.http.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestMetrics(t *testing.T) {
	monitor := &Monitor{}
	now := time.Now()
	monitor.Configure([]string{"ubuntu"}, time.Minute)
	monitor.PoolStart("ubuntu", now, now.Add(time.Minute))
	monitor.PoolFailure("ubuntu", "fetch_jobs", "unavailable", now)
	server := New("", monitor)

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	server.http.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
}

func TestUIServesUnownedPaths(t *testing.T) {
	ui := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	server := New("", &Monitor{}, Options{UI: ui})

	tests := []struct {
		path string
		code int
	}{
		{"/", http.StatusTeapot},
		{"/pools/ubuntu", http.StatusTeapot},
		{"/healthz", http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()
			server.http.Handler.ServeHTTP(response, request)

			if response.Code != test.code {
				t.Fatalf("status = %d, want %d", response.Code, test.code)
			}
			if response.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("Content-Security-Policy is missing")
			}
		})
	}
}
