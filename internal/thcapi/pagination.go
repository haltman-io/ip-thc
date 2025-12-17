package thcapi

// Pagination reference (as documented by ip.thc.org):
// - First request uses "page_state": ""
// - Response includes "next_page_state": "<token>"
// - Next request sets "page_state" to previous "next_page_state"
// - Repeat until response "next_page_state" == ""
//
// The loop is implemented in internal/app/run.go (processTarget).
