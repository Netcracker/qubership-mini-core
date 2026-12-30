package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/tenantsfile"
)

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

	parsed, err := tenantsfile.Parse(data)
	if err != nil {
		return routes.Routes{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return routes.Routes{Routes: parsed.Routes}, nil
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
