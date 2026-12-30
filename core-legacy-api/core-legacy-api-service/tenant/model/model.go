package model

// StatusActive is the only status the read API reports. The snapshot describes provisioned tenants, so there is no
// lifecycle state to read and every tenant is active.
const StatusActive = "ACTIVE"

// Tenant is a tenant as the read API presents it. Every field is always present in the response: a value the tenants
// file leaves out is served as an empty string, never as null and never omitted.
//
// The API passes tenants by pointer so that a list and the diff of two lists do not copy them; a tenant is never changed
// after it is parsed, so every holder may share it.
type Tenant struct {
	ExternalID string `json:"externalId"`
	Name       string `json:"name"`
	DomainName string `json:"domainName"`
	Namespace  string `json:"namespace"`
	Status     string `json:"status"`
}
