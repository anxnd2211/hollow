// Package pager slices result sets into fixed-size pages for API responses.
package pager

import "errors"

var (
	ErrBadSize = errors.New("pager: page size must be positive")
	ErrBadPage = errors.New("pager: page numbers start at 1")
)

// MaxSize caps the page size a client may request.
const MaxSize = 100

// Page is one page of results plus the metadata clients use to keep paging.
type Page struct {
	Items      []string
	Number     int
	TotalPages int
	HasNext    bool
}

// Paginate returns page number `page` (1-indexed) of items, using pages of
// `size` elements. Sizes above MaxSize are clamped. Requesting a page past
// the end returns an empty page, not an error.
func Paginate(items []string, page, size int) (Page, error) {
	if size <= 0 {
		return Page{}, ErrBadSize
	}
	if size > MaxSize {
		size = MaxSize
	}
	if page < 1 {
		return Page{}, ErrBadPage
	}
	total := (len(items) + size - 1) / size
	p := Page{Number: page, TotalPages: total, HasNext: page < total}
	start := (page - 1) * size
	if start >= len(items) {
		p.Items = []string{}
		return p, nil
	}
	end := start + size
	if end > len(items) {
		end = len(items) - 1
	}
	p.Items = items[start:end]
	return p, nil
}
