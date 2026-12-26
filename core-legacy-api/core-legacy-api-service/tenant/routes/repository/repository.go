package repository

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
)

var logger = logging.GetLogger("TenantRoutesRepository")

// Repository reads the route configuration from the files the chart mounts. It reads on every call, so a changed ConfigMap
// is served as soon as the kubelet has published it. The files are optional: an absent file is an empty configuration.
type Repository struct {
	tenantsPath string
	commonPath  string
}

// New returns a repository over the routes in the tenants file at tenantsPath and the common hosts at commonPath.
func New(tenantsPath, commonPath string) *Repository {
	return &Repository{tenantsPath: tenantsPath, commonPath: commonPath}
}

// Load reads the tenants file and the common hosts. A file that cannot be read or parsed is an error; an absent file is an
// empty configuration.
func (r *Repository) Load() (routes.Routes, error) {
	loadedRoutes, err := load(r.tenantsPath)
	if err != nil {
		return routes.Routes{}, err
	}
	loadedRoutes.Common, err = loadCommon(r.commonPath)
	if err != nil {
		return routes.Routes{}, err
	}
	return loadedRoutes, nil
}

// tenantEntry is one tenant in the tenants file. A tenant may carry its own routes directly; those routes belong to
// that tenant and do not need a tenant id in every route.
type tenantEntry struct {
	ExternalID string         `json:"externalId"`
	Routes     []routes.Route `json:"routes"`
}

// UnmarshalJSON rejects the removed domainName field explicitly, so an old tenants file fails loudly instead of being
// served without it.
func (e *tenantEntry) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if _, ok := raw["domainName"]; ok {
		return fmt.Errorf("domainName is deprecated and no longer supported")
	}
	type plain tenantEntry
	return json.Unmarshal(data, (*plain)(e))
}

// routesFile is the current tenants file shape. The top-level Routes are common routes visible to every tenant; routes
// inside a tenant are owned by that tenant.
type routesFile struct {
	Tenants []tenantEntry  `json:"tenants"`
	Routes  []routes.Route `json:"routes"`
}

// load reads the routes from the tenants file. The current file is an object with a top-level "routes" array for common
// routes and optional "routes" arrays inside each tenant for that tenant's routes. A bare tenants array remains valid:
// its nested tenant routes are read, and it has no common routes. An absent file is an empty configuration. A file that
// cannot be parsed is an error. Routes without an id or a host cannot be served and are dropped with a warning.
func load(path string) (routes.Routes, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return routes.Routes{}, nil
	}
	if err != nil {
		return routes.Routes{}, err
	}

	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		var tenants []tenantEntry
		if err := json.Unmarshal(data, &tenants); err != nil {
			return routes.Routes{}, fmt.Errorf("parse %s: %w", path, err)
		}
		return routes.Routes{Routes: tenantRoutes(tenants)}, nil
	}

	var file routesFile
	if err := json.Unmarshal(data, &file); err != nil {
		return routes.Routes{}, fmt.Errorf("parse %s: %w", path, err)
	}

	loadedRoutes := normalizeRoutes(file.Routes)
	loadedRoutes = append(loadedRoutes, tenantRoutes(file.Tenants)...)
	return routes.Routes{Routes: loadedRoutes}, nil
}

// tenantRoutes flattens the routes nested under each tenant, assigning the owning tenant's externalId. A tenant without
// an externalId cannot own routes, so its routes are skipped with a warning rather than becoming common routes.
func tenantRoutes(tenants []tenantEntry) []routes.Route {
	loadedRoutes := make([]routes.Route, 0)
	for _, tenant := range tenants {
		if len(tenant.Routes) == 0 {
			continue
		}
		if tenant.ExternalID == "" {
			logger.Warnf("Skipping routes for tenant without externalId")
			continue
		}
		for _, route := range normalizeRoutes(tenant.Routes) {
			route.Tenant = tenant.ExternalID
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

// loadCommon reads common-external-routes.json: a JSON array of hosts that every tenant trusts. An absent file is an empty
// list, as an absent tenants file is. A file that cannot be parsed is an error.
func loadCommon(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}

	var hosts []string
	if err := json.Unmarshal(data, &hosts); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	common := make([]string, 0, len(hosts))
	for _, host := range hosts {
		if host != "" {
			common = append(common, host)
		}
	}
	return common, nil
}
