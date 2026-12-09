package repository

import (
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
	routesPath string
	commonPath string
}

// New returns a repository over the routes file at routesPath and the common hosts at commonPath.
func New(routesPath, commonPath string) *Repository {
	return &Repository{routesPath: routesPath, commonPath: commonPath}
}

// Load reads the routes file and the common hosts. A file that cannot be read or parsed is an error; an absent file is an
// empty configuration.
func (r *Repository) Load() (routes.Routes, error) {
	loadedRoutes, err := load(r.routesPath)
	if err != nil {
		return routes.Routes{}, err
	}
	loadedRoutes.Common, err = loadCommon(r.commonPath)
	if err != nil {
		return routes.Routes{}, err
	}
	return loadedRoutes, nil
}

// load reads the routes file. An absent file is an empty configuration, the same as an absent tenants file. A file that
// cannot be parsed is an error. Routes without an id or a host cannot be served and are dropped with a warning.
func load(path string) (routes.Routes, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return routes.Routes{}, nil
	}
	if err != nil {
		return routes.Routes{}, err
	}

	var loaded routes.Routes
	if err := json.Unmarshal(data, &loaded); err != nil {
		return routes.Routes{}, fmt.Errorf("parse %s: %w", path, err)
	}

	loadedRoutes := make([]routes.Route, 0, len(loaded.Routes))
	for i, route := range loaded.Routes {
		if route.ID == "" || route.Host == "" {
			logger.Warnf("Skipping route %d: id and host are required", i)
			continue
		}
		if route.Name == "" {
			route.Name = route.ID
		}
		loadedRoutes = append(loadedRoutes, route)
	}
	loaded.Routes = loadedRoutes
	return loaded, nil
}

// loadCommon reads common-external-routes.json: a JSON array of hosts that every tenant trusts. An absent file is an empty
// list, as an absent routes file is. A file that cannot be parsed is an error.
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
