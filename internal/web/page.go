package web

import (
	"errors"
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

	const maxInt = int(^uint(0) >> 1)
	if number-1 > maxInt/size {
		return pageQuery{}, errInvalidPage
	}

	return pageQuery{number: number, size: size}, nil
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
	values := url.Values{}
	for key, list := range query {
		values[key] = append([]string(nil), list...)
	}

	values.Del(pageParam)
	if number > 1 {
		values.Set(pageParam, strconv.Itoa(number))
	}

	encoded := values.Encode()
	if encoded == "" {
		return "?"
	}
	return "?" + encoded
}
