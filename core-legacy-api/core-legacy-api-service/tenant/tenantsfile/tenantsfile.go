// Package tenantsfile parses the tenants.json file shared by the tenant snapshot and the route repository. Parsing in
// one place keeps both readers on the same file shape and validation rules.
package tenantsfile

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
)

var logger = logging.GetLogger("tenants-file")

// Tenant is one tenant entry of the tenants file together with its nested routes.
type Tenant struct {
	TenantID  string         `json:"tenantId"`
	Name      string         `json:"name"`
	Namespace string         `json:"namespace"`
	Routes    []routes.Route `json:"routes"`
}

// UnmarshalJSON rejects the removed domainName field explicitly, so an old tenants file fails loudly instead of being
// served without it.
func (t *Tenant) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if _, ok := raw["domainName"]; ok {
		return fmt.Errorf("domainName is deprecated and no longer supported")
	}
	type plain Tenant
	return json.Unmarshal(data, (*plain)(t))
}

// Document is the parsed tenants file. Tenants keeps file order; Routes is the flattened, normalized route list with
// top-level common routes followed by each tenant's nested routes assigned to that tenant.
type Document struct {
	Tenants []Tenant
	Routes  []routes.Route
}

type document struct {
	Tenants *[]Tenant      `json:"tenants"`
	Routes  []routes.Route `json:"routes"`
}

// Parse accepts both file shapes: the canonical object with a "tenants" array beside an optional "routes" array, and
// the older bare tenants array for migration. The object must carry the "tenants" key. A route without an id or a host
// is skipped with a warning; a route without a name gets the id as its name.
func Parse(data []byte) (Document, error) {
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		var tenants []Tenant
		if err := json.Unmarshal(data, &tenants); err != nil {
			return Document{}, err
		}
		return Document{Tenants: tenants, Routes: tenantRoutes(tenants)}, nil
	}

	var file document
	if err := json.Unmarshal(data, &file); err != nil {
		return Document{}, err
	}
	if file.Tenants == nil {
		return Document{}, fmt.Errorf("tenants key is required")
	}

	loadedRoutes := normalizeRoutes(file.Routes)
	loadedRoutes = append(loadedRoutes, tenantRoutes(*file.Tenants)...)
	return Document{Tenants: *file.Tenants, Routes: loadedRoutes}, nil
}

// tenantRoutes flattens the routes nested under each tenant, assigning the owning tenant's tenantId. A tenant without a
// tenantId cannot own routes, so its routes are skipped with a warning rather than becoming common routes.
func tenantRoutes(tenants []Tenant) []routes.Route {
	loadedRoutes := make([]routes.Route, 0)
	for _, tenant := range tenants {
		if len(tenant.Routes) == 0 {
			continue
		}
		if tenant.TenantID == "" {
			logger.Warnf("Skipping routes for tenant without tenantId")
			continue
		}
		for _, route := range normalizeRoutes(tenant.Routes) {
			route.Tenant = tenant.TenantID
			loadedRoutes = append(loadedRoutes, route)
		}
	}
	return loadedRoutes
}

// normalizeRoutes drops routes that cannot be served and fills the name default. Top-level routes keep any explicit
// tenant field for compatibility with the older flat shape; nested routes get their tenant from tenantRoutes.
func normalizeRoutes(entries []routes.Route) []routes.Route {
	normalized := make([]routes.Route, 0, len(entries))
	for i, route := range entries {
		if route.ID == "" || route.Host == "" {
			logger.Warnf("Skipping route %d: id and host are required", i)
			continue
		}
		if route.Name == "" {
			route.Name = route.ID
		}
		normalized = append(normalized, route)
	}
	return normalized
}
