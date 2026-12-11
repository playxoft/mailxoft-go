package mailxoft

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Bool returns a pointer to v, for optional fields such as Tracking.Opens.
func Bool(v bool) *bool { return &v }

// String returns a pointer to v, for optional fields that may be empty.
func String(v string) *string { return &v }

// Nullable is the value of a field that can also be cleared with JSON null,
// such as a description or a forwarding address. Leave the field nil to keep
// the current value, use Set to change it, or Clear to remove it.
//
//	client.Audiences.Update(ctx, id, &mailxoft.UpdateAudienceParams{Description: mailxoft.Clear[string]()})
type Nullable[T any] struct {
	value T
	null  bool
}

// Set returns a Nullable that sets the field to v.
func Set[T any](v T) *Nullable[T] { return &Nullable[T]{value: v} }

// Clear returns a Nullable that sends null, which clears the field.
func Clear[T any]() *Nullable[T] { return &Nullable[T]{null: true} }

// Value returns the value, and false when the field is cleared.
func (n Nullable[T]) Value() (T, bool) { return n.value, !n.null }

// MarshalJSON writes the value, or null when cleared.
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if n.null {
		return []byte("null"), nil
	}
	return encodeJSON(n.value)
}

// RequestOption changes one call. See WithIdempotencyKey.
type RequestOption func(*requestOptions)

type requestOptions struct {
	idempotencyKey string
}

// WithIdempotencyKey sends the Idempotency-Key header (1 to 256 characters).
// The same key within 24 hours returns the first answer and never sends twice.
// Without it the SDK makes a random key per call, so its own retries are safe;
// pass your own (for example "receipt-" + orderID) to also cover your code
// running twice.
func WithIdempotencyKey(key string) RequestOption {
	return func(o *requestOptions) { o.idempotencyKey = key }
}

// idempotencyKey returns the key from opts, else a new random one.
func idempotencyKey(opts []RequestOption) string {
	var o requestOptions
	for _, opt := range opts {
		opt(&o)
	}
	if o.idempotencyKey == "" {
		return newIdempotencyKey()
	}
	return o.idempotencyKey
}

// ListParams are the paging parameters of every list. Lists are newest first.
type ListParams struct {
	// Limit is the page size, 1 to 100. Zero uses the API default (50).
	Limit int
	// Cursor is the NextCursor of the previous page.
	Cursor string
}

// Page is one page of a list.
type Page[T any] struct {
	Data []T `json:"data"`
	// NextCursor is the cursor of the next page, empty on the last page.
	NextCursor string `json:"next_cursor"`
}

// HasMore reports whether there is a next page.
func (p *Page[T]) HasMore() bool { return p.NextCursor != "" }

// Deleted is the answer of every delete.
type Deleted struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

// Iter walks every item of a list, fetching pages as it goes.
//
//	it := client.Contacts.ListAll(ctx, &mailxoft.ListContactsParams{Status: "subscribed"})
//	for it.Next() {
//		contact := it.Current()
//	}
//	if err := it.Err(); err != nil { ... }
type Iter[T any] struct {
	ctx     context.Context
	fetch   func(ctx context.Context, cursor string) (*Page[T], error)
	cursor  string
	buffer  []T
	current T
	err     error
	last    bool
}

func newIter[T any](ctx context.Context, cursor string, fetch func(context.Context, string) (*Page[T], error)) *Iter[T] {
	return &Iter[T]{ctx: ctx, fetch: fetch, cursor: cursor}
}

// Next moves to the next item. It returns false at the end or on an error; check Err.
func (it *Iter[T]) Next() bool {
	for len(it.buffer) == 0 {
		if it.err != nil || it.last {
			return false
		}
		page, err := it.fetch(it.ctx, it.cursor)
		if err != nil {
			it.err = err
			return false
		}
		it.buffer = page.Data
		it.cursor = page.NextCursor
		it.last = page.NextCursor == ""
	}
	it.current, it.buffer = it.buffer[0], it.buffer[1:]
	return true
}

// Current is the item Next moved to.
func (it *Iter[T]) Current() T { return it.current }

// Err is the error that stopped the walk, if any.
func (it *Iter[T]) Err() error { return it.err }

// query collects query parameters, skipping empty ones.
type query url.Values

func newQuery(limit int, cursor string) query {
	q := query{}
	if limit > 0 {
		q.set("limit", strconv.Itoa(limit))
	}
	q.set("cursor", cursor)
	return q
}

func (q query) set(name, value string) {
	if value != "" {
		url.Values(q).Set(name, value)
	}
}

func (q query) setBool(name string, value *bool) {
	if value != nil {
		q.set(name, strconv.FormatBool(*value))
	}
}

func (q query) values() url.Values { return url.Values(q) }

// orEmpty sends {} instead of null when params is nil.
func orEmpty[T any](params *T) any {
	if params == nil {
		return struct{}{}
	}
	return params
}

// listPage fetches one page of a plain list.
func listPage[T any](ctx context.Context, t *transport, path string, q query) (*Page[T], error) {
	out := new(Page[T])
	err := t.do(ctx, request{method: http.MethodGet, path: path, query: q.values()}, out)
	return result(out, err)
}

// listParams reads nil-safe paging values.
func listParams(p *ListParams) (int, string) {
	if p == nil {
		return 0, ""
	}
	return p.Limit, p.Cursor
}

// remove is a DELETE. When an earlier try got no answer it may have deleted
// the item already, so not_found then counts as done.
func remove(ctx context.Context, t *transport, path, id string) (*Deleted, error) {
	out := new(Deleted)
	err := t.do(ctx, request{
		method: http.MethodDelete,
		path:   path,
		afterLostAnswer: func(_ context.Context, err *Error) bool {
			if err.Code != CodeNotFound {
				return false
			}
			*out = Deleted{ID: id, Deleted: true}
			return true
		},
	}, out)
	return result(out, err)
}
