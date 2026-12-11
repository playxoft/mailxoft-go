package mailxoft

import (
	"context"
	"net/http"
)

// AnalyticsParams is the query of GET /v1/analytics. Days are UTC, both ends
// included, at most 90 days.
type AnalyticsParams struct {
	// From is the first day, e.g. 2026-12-01. Default: 30 days before To.
	From string
	// To is the last day. Default: today (UTC).
	To string
	// Tag is name:value: only emails with this tag.
	Tag string
	// GroupBy "day" adds Days, the numbers of every day in the range.
	GroupBy string
}

// EngagementCounts are opens or clicks in a range.
type EngagementCounts struct {
	// Unique counts emails opened (or clicked) for the first time in the range.
	Unique int `json:"unique"`
	// Total counts every open (or click), repeats included.
	Total int `json:"total"`
	// Machine is the part of Total that looks automatic.
	Machine int `json:"machine"`
	// UniqueHuman counts emails with a first open (or click) that does not look automatic.
	UniqueHuman int `json:"unique_human"`
}

// AnalyticsRates are 0 to 1, or nil when there is nothing to divide by.
type AnalyticsRates struct {
	Delivery   *float64 `json:"delivery"`
	Bounce     *float64 `json:"bounce"`
	Complaint  *float64 `json:"complaint"`
	Open       *float64 `json:"open"`
	Click      *float64 `json:"click"`
	OpenHuman  *float64 `json:"open_human"`
	ClickHuman *float64 `json:"click_human"`
}

// AnalyticsNumbers are the counts of a range or a day.
type AnalyticsNumbers struct {
	// Sent counts recipients Amazon SES accepted.
	Sent      int `json:"sent"`
	Delivered int `json:"delivered"`
	// Bounced counts hard bounces.
	Bounced    int              `json:"bounced"`
	Complained int              `json:"complained"`
	Opened     EngagementCounts `json:"opened"`
	Clicked    EngagementCounts `json:"clicked"`
	Rates      AnalyticsRates   `json:"rates"`
}

// AnalyticsDay is the numbers of one day.
type AnalyticsDay struct {
	Day string `json:"day"`
	AnalyticsNumbers
}

// AnalyticsResponse is the answer of AnalyticsService.Get.
type AnalyticsResponse struct {
	From   string           `json:"from"`
	To     string           `json:"to"`
	Tag    string           `json:"tag"`
	Totals AnalyticsNumbers `json:"totals"`
	// Days is set with GroupBy "day": every day of the range, oldest first.
	Days []AnalyticsDay `json:"days,omitempty"`
}

// AnalyticsService reads sending numbers.
type AnalyticsService struct {
	http *transport
}

// Get returns sent, delivered, bounced and complained recipients, and opens and
// clicks with rates, for a range of UTC days. GET /v1/analytics.
func (s *AnalyticsService) Get(ctx context.Context, params *AnalyticsParams) (*AnalyticsResponse, error) {
	q := query{}
	if params != nil {
		q.set("from", params.From)
		q.set("to", params.To)
		q.set("tag", params.Tag)
		q.set("group_by", params.GroupBy)
	}
	out := new(AnalyticsResponse)
	err := s.http.do(ctx, request{method: http.MethodGet, path: "/analytics", query: q.values()}, out)
	return result(out, err)
}
