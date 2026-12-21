package web

import (
	"testing"
	"time"

	"github.com/maveonair/farm/internal/instance"
	"github.com/maveonair/farm/internal/reconcile"
)

func TestRelative(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		offset time.Duration
		want   string
	}{
		{-45 * time.Second, "45 seconds ago"},
		{-time.Minute, "1 minute ago"},
		{-10 * time.Minute, "10 minutes ago"},
		{-3 * time.Hour, "3 hours ago"},
		{-50 * time.Hour, "2 days ago"},
		{0, "now"},
		{2 * time.Hour, "in 2 hours"},
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			if got := relative(now, now.Add(test.offset)); got != test.want {
				t.Errorf("relative() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestEventDetails(t *testing.T) {
	tests := []struct {
		name   string
		values []any
		want   string
	}{
		{"lifecycle", []any{reconcile.StageWaitRunner, instance.ResultFailed, instance.ReasonRunnerOffline}, "wait runner · failed · runner offline"},
		{"no result", []any{reconcile.StageWaitRunner, instance.Result(""), instance.ReasonRunnerOffline}, "wait runner · runner offline"},
		{"activity", []any{instance.ResultFailed, instance.ReasonRunnerOffline}, "failed · runner offline"},
		{"empty", []any{instance.Result(""), instance.Reason("")}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := eventDetails(test.values...); got != test.want {
				t.Errorf("eventDetails() = %q, want %q", got, test.want)
			}
		})
	}
}
