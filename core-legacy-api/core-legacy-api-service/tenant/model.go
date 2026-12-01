package tenant

import "github.com/netcracker/qubership-core-lib-go/v3/logging"

// logger is the package's only logger.
var logger = logging.GetLogger("tenant")

// StatusActive is the only status the read API can report. The snapshot describes provisioned tenants, so there is no
// lifecycle state to read and every tenant is active.
const StatusActive = "ACTIVE"

// Tenant is a tenant as the read API presents it. Every field is always present in the response: a value the tenants file
// leaves out is served as an empty string, never as null and never omitted.
type Tenant struct {
	ExternalID string `json:"externalId"`
	Name       string `json:"name"`
	DomainName string `json:"domainName"`
	Namespace  string `json:"namespace"`
	Status     string `json:"status"`
}
