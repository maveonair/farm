package web

import (
	"errors"
	"math"
	"net/url"
	"strconv"
	"testing"
)

func TestParsePage(t *testing.T) {
	lastPage := math.MaxInt/defaultPageSize + 1
	tests := []struct {
		name   string
		value  string
		offset int
		err    error
	}{
		{name: "default"},
		{name: "second page", value: "2", offset: defaultPageSize},
		{name: "largest offset", value: strconv.Itoa(lastPage), offset: (lastPage - 1) * defaultPageSize},
		{name: "offset overflow", value: strconv.Itoa(lastPage + 1), err: errInvalidPage},
		{name: "zero", value: "0", err: errInvalidPage},
		{name: "invalid", value: "next", err: errInvalidPage},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query, err := parsePage(url.Values{pageParam: {test.value}}, defaultPageSize)
			if !errors.Is(err, test.err) {
				t.Fatalf("parsePage() error = %v, want %v", err, test.err)
			}
			if err == nil && query.offset() != test.offset {
				t.Errorf("offset = %d, want %d", query.offset(), test.offset)
			}
		})
	}
}

func TestPageLink(t *testing.T) {
	values := url.Values{pageParam: {"2"}, "pool": {"ubuntu", "debian"}}
	if got := pageLink(values, 1); got != "?pool=ubuntu&pool=debian" {
		t.Errorf("first page = %q", got)
	}
	if got := pageLink(values, 3); got != "?page=3&pool=ubuntu&pool=debian" {
		t.Errorf("next page = %q", got)
	}
	if got := values.Get(pageParam); got != "2" {
		t.Errorf("original page changed to %q", got)
	}
	if got := pageLink(nil, 2); got != "?page=2" {
		t.Errorf("next page without filters = %q", got)
	}
}
