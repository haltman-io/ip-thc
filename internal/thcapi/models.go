package thcapi

// ResultItem is a normalized domain result carried through the pipeline.
// For reverse-DNS and subdomain lookups the metadata fields are populated; for
// CNAME lookups only Domain is set (the API returns plain strings).
type ResultItem struct {
	Domain       string `json:"domain"`
	ApexDomain   string `json:"apex_domain,omitempty"`
	Country      string `json:"country,omitempty"`
	City         string `json:"city,omitempty"`
	ASN          string `json:"asn,omitempty"`
	TLD          string `json:"tld,omitempty"`
	Organization string `json:"organization,omitempty"`
	LastSeenOn   string `json:"last_seen_on,omitempty"`
}

type ReverseDNSRequest struct {
	IPAddress string `json:"ip_address"`
	PageState string `json:"page_state"`
	Limit     int    `json:"limit"`
}

type ReverseDNSResponse struct {
	Comment         string             `json:"comment"`
	ProcessedIP     string             `json:"processed_ip_address"`
	MatchingRecords int                `json:"matching_records"`
	Domains         []ReverseDNSDomain `json:"domains"`
	NextPageState   string             `json:"next_page_state"`
}

type ReverseDNSDomain struct {
	ApexDomain   string `json:"apex_domain"`
	Domain       string `json:"domain"`
	Country      string `json:"country"`
	City         string `json:"city"`
	ASN          string `json:"asn"`
	TLD          string `json:"tld"`
	Organization string `json:"organization"`
	LastSeenOn   string `json:"last_seen_on"`
}

type SubdomainRequest struct {
	Domain    string `json:"domain"`
	PageState string `json:"page_state"`
	Limit     int    `json:"limit"`
}

type SubdomainResponse struct {
	Comment         string            `json:"comment"`
	ProcessedDomain string            `json:"processed_domain"`
	MatchingRecords int               `json:"matching_records"`
	Domains         []SubdomainDomain `json:"domains"`
	NextPageState   string            `json:"next_page_state"`
}

type SubdomainDomain struct {
	Domain     string `json:"domain"`
	LastSeenOn string `json:"last_seen_on"`
}

type CNAMERequest struct {
	TargetDomain string `json:"target_domain"`
	PageState    string `json:"page_state"`
	Limit        int    `json:"limit"`
}

type CNAMEResponse struct {
	Comment               string   `json:"comment"`
	ProcessedTargetDomain string   `json:"processed_target_domain"`
	MatchingRecords       int      `json:"matching_records"`
	Domains               []string `json:"domains"`
	NextPageState         string   `json:"next_page_state"`
}

type RateHeaders struct {
	Limit          int
	Rate           string
	Remaining      int
	RemainingValid bool
}
