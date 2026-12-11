package mailxoft

import (
	"testing"
)

func page(ids []string, next any) responder {
	data := []any{}
	for _, id := range ids {
		data = append(data, map[string]any{"id": id, "email": id + "@example.com"})
	}
	return answer(200, map[string]any{"data": data, "next_cursor": next})
}

func TestListAllWalksEveryPagePassingTheCursorAndFilters(t *testing.T) {
	api := newFakeAPI(t, page([]string{"con_3", "con_2"}, "con_2"), page([]string{"con_1"}, nil))
	it := api.client().Contacts.ListAll(ctx, &ListContactsParams{Limit: 2, AudienceID: "aud_1", Status: "subscribed"})
	var ids []string
	for it.Next() {
		ids = append(ids, it.Current().ID)
	}
	if err := it.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 || ids[0] != "con_3" || ids[2] != "con_1" {
		t.Errorf("ids = %v", ids)
	}
	calls := api.Calls()
	if len(calls) != 2 {
		t.Fatalf("calls = %d", len(calls))
	}
	if calls[0].Query.Encode() != "audience_id=aud_1&limit=2&status=subscribed" {
		t.Errorf("first query = %s", calls[0].Query.Encode())
	}
	if calls[1].Query.Encode() != "audience_id=aud_1&cursor=con_2&limit=2&status=subscribed" {
		t.Errorf("second query = %s", calls[1].Query.Encode())
	}
}

func TestListAllStopsFetchingWhenTheLoopStops(t *testing.T) {
	api := newFakeAPI(t, page([]string{"dom_2", "dom_1"}, "dom_1"), page([]string{"dom_0"}, nil))
	it := api.client().Domains.ListAll(ctx, nil)
	if !it.Next() || it.Current().ID != "dom_2" {
		t.Fatal("first item")
	}
	if len(api.Calls()) != 1 {
		t.Errorf("fetched %d pages for one item", len(api.Calls()))
	}
}

func TestListAllHandlesAnEmptyListAndErrors(t *testing.T) {
	api := newFakeAPI(t, page(nil, nil))
	it := api.client().Templates.ListAll(ctx, nil)
	if it.Next() || it.Err() != nil {
		t.Errorf("empty list: next true or err %v", it.Err())
	}

	api = newFakeAPI(t, page([]string{"sup_1"}, "sup_1"), apiError(403, "restricted_api_key"))
	all := api.client().Suppressions.ListAll(ctx, nil)
	count := 0
	for all.Next() {
		count++
	}
	if count != 1 || asAPIError(t, all.Err()).Code != CodeRestrictedAPIKey {
		t.Errorf("count %d, err %v", count, all.Err())
	}
}

func TestListAllCoversEveryList(t *testing.T) {
	api := newFakeAPI(t)
	c := api.client()
	walk := func(next func() bool, err func() error) {
		for next() {
		}
		if err() != nil {
			t.Error(err())
		}
	}
	e := c.Emails.ListAll(ctx, nil)
	walk(e.Next, e.Err)
	a := c.Audiences.ListAll(ctx, nil)
	walk(a.Next, a.Err)
	b := c.Broadcasts.ListAll(ctx, nil)
	walk(b.Next, b.Err)
	w := c.Webhooks.ListAll(ctx, nil)
	walk(w.Next, w.Err)
	ia := c.Inbound.Addresses.ListAll(ctx, nil)
	walk(ia.Next, ia.Err)
	ie := c.Inbound.Emails.ListAll(ctx, &ListInboundEmailsParams{Q: "invoice"})
	walk(ie.Next, ie.Err)
	if len(api.Calls()) != 6 {
		t.Errorf("calls = %d", len(api.Calls()))
	}
}
