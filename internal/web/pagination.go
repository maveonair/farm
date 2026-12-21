package web

import (
	"errors"
	"maps"
	"math"
	"net/http"
	"net/url"
	"strconv"
)

const (
	defaultPageSize = 25
	poolPageSize    = 10
	pageParam       = "page"
)

var errInvalidPage = errors.New("invalid page")

type pageQuery struct {
	number int
	size   int
}

// limit fetches one extra item to detect a following page.
func (q pageQuery) limit() int {
	return q.size + 1
}

func (q pageQuery) offset() int {
	return (q.number - 1) * q.size
}

func parsePage(query url.Values, size int) (pageQuery, error) {
	value := query.Get(pageParam)
	if value == "" {
		return pageQuery{number: 1, size: size}, nil
	}

	number, err := strconv.Atoi(value)
	if err != nil || number <= 0 {
		return pageQuery{}, errInvalidPage
	}

	if number-1 > math.MaxInt/size {
		return pageQuery{}, errInvalidPage
	}

	return pageQuery{number: number, size: size}, nil
}

func (h *Handler) pagination(w http.ResponseWriter, r *http.Request, values url.Values, size int) (pageQuery, bool) {
	query, err := parsePage(values, size)
	if err != nil {
		h.fail(w, r, http.StatusBadRequest, "Invalid page.")
		return pageQuery{}, false
	}
	return query, true
}

// pager holds the links rendered below a paginated list.
type pager struct {
	Number int
	Prev   string
	Next   string
}

func (p pager) Visible() bool {
	return p.Prev != "" || p.Next != ""
}

// paginate trims the extra item fetched by limit and builds page links that keep other filters.
func paginate[T any](items []T, q pageQuery, query url.Values) ([]T, pager) {
	result := pager{Number: q.number}

	if len(items) > q.size {
		items = items[:q.size]
		result.Next = pageLink(query, q.number+1)
	}
	if q.number > 1 {
		result.Prev = pageLink(query, q.number-1)
	}

	return items, result
}

func pageLink(query url.Values, number int) string {
	values := make(url.Values, len(query))
	maps.Copy(values, query)

	values.Del(pageParam)
	if number > 1 {
		values.Set(pageParam, strconv.Itoa(number))
	}

	return "?" + values.Encode()
}
