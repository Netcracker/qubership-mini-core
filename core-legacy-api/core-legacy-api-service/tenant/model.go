package tenant

// StatusActive is the only status the read API can report. The snapshot describes provisioned tenants, so there is no
// lifecycle state to read and every tenant is active.
const StatusActive = "ACTIVE"

// Tenant is a tenant as the read API presents it. Only Name is non-nullable: a tenant has no identity-provider id until
// it is activated, and its domain name and namespace are set only on registration and update.
type Tenant struct {
	ExternalID *string `json:"externalId"`
	Name       string  `json:"name"`
	DomainName *string `json:"domainName"`
	Namespace  *string `json:"namespace"`
	Status     string  `json:"status"`
}
