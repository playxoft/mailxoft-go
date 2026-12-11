package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// DomainStatus says whether a domain can send. Only verified domains can.
type DomainStatus string

const (
	DomainStatusPending          DomainStatus = "pending"
	DomainStatusVerified         DomainStatus = "verified"
	DomainStatusFailed           DomainStatus = "failed"
	DomainStatusTemporaryFailure DomainStatus = "temporary_failure"
)

// DomainRecord is one DNS record to add for a domain.
type DomainRecord struct {
	// Purpose is dkim, mail_from_mx, mail_from_spf or dmarc.
	Purpose string `json:"purpose"`
	// Type is CNAME, MX or TXT.
	Type string `json:"type"`
	// Name is the full name, e.g. abc123._domainkey.example.com.
	Name  string `json:"name"`
	Value string `json:"value"`
	// Priority is set for MX records only.
	Priority *int `json:"priority"`
	// Required is false for DMARC: recommended, not needed to send.
	Required bool `json:"required"`
	// Status is pending, found, missing, mismatch or covered.
	Status        string     `json:"status"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
}

// DomainSummary is a domain in a list.
type DomainSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Purpose is sending or broadcast.
	Purpose       string       `json:"purpose"`
	Status        DomainStatus `json:"status"`
	CreatedAt     time.Time    `json:"created_at"`
	LastCheckedAt *time.Time   `json:"last_checked_at"`
	VerifiedAt    *time.Time   `json:"verified_at"`
}

// DomainDMARC is what was found about the domain's DMARC record.
type DomainDMARC struct {
	Found  bool   `json:"found"`
	Record string `json:"record"`
	Parent string `json:"parent"`
}

// DomainSES is the domain's status in Amazon SES.
type DomainSES struct {
	IdentityStatus string `json:"identity_status"`
	DkimStatus     string `json:"dkim_status"`
	MailFromStatus string `json:"mail_from_status"`
}

// Domain is one domain with its DNS records.
type Domain struct {
	DomainSummary
	MailFromDomain string         `json:"mail_from_domain"`
	DMARC          DomainDMARC    `json:"dmarc"`
	SES            DomainSES      `json:"ses"`
	Records        []DomainRecord `json:"records"`
}

// CreateDomainParams is the body of POST /v1/domains.
type CreateDomainParams struct {
	Name string `json:"name"`
	// Purpose is sending (the default) or broadcast.
	Purpose string `json:"purpose,omitempty"`
}

// AutoDNSRecord is a DNS record added to the domain's Cloudflare zone.
type AutoDNSRecord struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// SkippedDNSRecord is a DNS record that was not added, and why.
type SkippedDNSRecord struct {
	Type string `json:"type"`
	Name string `json:"name"`
	// Reason is exists, conflict or covered.
	Reason string `json:"reason"`
}

// AutoDNSResult is the answer of AutoDNS.
type AutoDNSResult struct {
	Created []AutoDNSRecord    `json:"created"`
	Skipped []SkippedDNSRecord `json:"skipped"`
	Domain  Domain             `json:"domain"`
}

// DeleteDomainResponse is the answer of DomainsService.Delete.
type DeleteDomainResponse struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
	// Note is set when the Amazon SES identity could not be removed.
	Note string `json:"note,omitempty"`
}

// DomainsService manages sending domains (/v1/domains). Needs a full access key.
type DomainsService struct {
	http *transport
}

// List returns one page of domains, newest first.
func (s *DomainsService) List(ctx context.Context, params *ListParams) (*Page[DomainSummary], error) {
	return listPage[DomainSummary](ctx, s.http, "/domains", newQuery(listParams(params)))
}

// ListAll walks every domain, fetching pages as it goes.
func (s *DomainsService) ListAll(ctx context.Context, params *ListParams) *Iter[DomainSummary] {
	limit, cursor := listParams(params)
	return newIter(ctx, cursor, func(ctx context.Context, cursor string) (*Page[DomainSummary], error) {
		return s.List(ctx, &ListParams{Limit: limit, Cursor: cursor})
	})
}

// Create adds a domain and answers with the DNS records to add.
func (s *DomainsService) Create(ctx context.Context, params *CreateDomainParams) (*Domain, error) {
	out := new(Domain)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/domains", body: orEmpty(params)}, out)
	return result(out, err)
}

// Get returns one domain with its DNS records.
func (s *DomainsService) Get(ctx context.Context, id string) (*Domain, error) {
	out := new(Domain)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("domains", id, "")}, out)
	return result(out, err)
}

// Verify checks the domain now (Amazon SES and DNS). Safe to retry.
func (s *DomainsService) Verify(ctx context.Context, id string) (*Domain, error) {
	out := new(Domain)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("domains", id, "/verify"), safeToRetry: true}, out)
	return result(out, err)
}

// AutoDNS adds the DNS records to the domain's Cloudflare zone, when the instance manages it.
func (s *DomainsService) AutoDNS(ctx context.Context, id string) (*AutoDNSResult, error) {
	out := new(AutoDNSResult)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("domains", id, "/auto-dns")}, out)
	return result(out, err)
}

// Delete removes a domain.
func (s *DomainsService) Delete(ctx context.Context, id string) (*DeleteDomainResponse, error) {
	out := new(DeleteDomainResponse)
	err := s.http.do(ctx, request{
		method: http.MethodDelete,
		path:   itemPath("domains", id, ""),
		afterLostAnswer: func(_ context.Context, err *Error) bool {
			if err.Code != CodeNotFound {
				return false
			}
			*out = DeleteDomainResponse{ID: id, Deleted: true}
			return true
		},
	}, out)
	return result(out, err)
}
