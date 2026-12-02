package site

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/netcracker/qubership-core-lib-go/v3/logging"
)

var logger = logging.GetLogger("SiteRoutes")

// Route is one published address of a service. A route with a tenant belongs to that tenant; a route without one is
// general and every tenant sees it. Site-management derived the same facts from annotated cluster routes.
type Route struct {
	// ID identifies the service. Routes of one tenant view that share an ID collapse into one, see Routes.For.
	ID string `json:"id"`
	// Name is what the services list shows. It falls back to ID.
	Name string `json:"name"`
	Host string `json:"host"`
	Path string `json:"path"`
	// Tenant is the externalId of the owning tenant, empty for a general route.
	Tenant string `json:"tenant"`
}

// Routes is the content of the routes file.
type Routes struct {
	Routes []Route `json:"routes"`
	// Common are the hosts of common-external-routes.json, which the controller reads from the tenant-manager-configs
	// ConfigMap for each request. They are trusted for every tenant, as the general hosts are. They are not in the file.
	Common []string `json:"-"`
}

// Load reads the routes file. An absent file is an empty configuration, the same as an absent tenants file. A file that
// cannot be parsed is an error. Routes without an id or a host cannot be served and are dropped with a warning.
func Load(path string) (Routes, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Routes{}, nil
	}
	if err != nil {
		return Routes{}, err
	}

	var loaded Routes
	if err := json.Unmarshal(data, &loaded); err != nil {
		return Routes{}, fmt.Errorf("parse %s: %w", path, err)
	}

	routes := make([]Route, 0, len(loaded.Routes))
	for i, route := range loaded.Routes {
		if route.ID == "" || route.Host == "" {
			logger.Warnf("Skipping route %d: id and host are required", i)
			continue
		}
		if route.Name == "" {
			route.Name = route.ID
		}
		routes = append(routes, route)
	}
	loaded.Routes = routes
	return loaded, nil
}

// LoadCommon reads common-external-routes.json: a JSON array of hosts that every tenant trusts. An absent file is an empty
// list, as an absent routes file is. A file that cannot be parsed is an error.
func LoadCommon(path string) ([]string, error) {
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

func (r Route) isGeneral() bool {
	return r.Tenant == ""
}

func (r Route) ownedBy(tenant string) bool {
	return tenant != "" && strings.EqualFold(r.Tenant, tenant)
}

// For returns the routes a tenant sees: its own and the general ones, in file order, one per service. When a tenant
// route and a general route have the same ID the tenant route wins, as it did in site-management. An empty tenant
// returns the general routes only.
func (r Routes) For(tenant string) []Route {
	visible := make([]Route, 0, len(r.Routes))
	position := make(map[string]int, len(r.Routes))

	for _, route := range r.Routes {
		if !route.isGeneral() && !route.ownedBy(tenant) {
			continue
		}
		at, seen := position[route.ID]
		switch {
		case !seen:
			position[route.ID] = len(visible)
			visible = append(visible, route)
		case visible[at].isGeneral() && !route.isGeneral():
			visible[at] = route
		}
	}
	return visible
}

// Own returns the routes that belong to the tenant itself, in file order. It is For without the general routes.
func (r Routes) Own(tenant string) []Route {
	own := []Route{}
	for _, route := range r.Routes {
		if route.ownedBy(tenant) {
			own = append(own, route)
		}
	}
	return own
}

// TenantHosts are the hosts of the routes that belong to the tenant itself.
func (r Routes) TenantHosts(tenant string) []string {
	hosts := []string{}
	for _, route := range r.Routes {
		if route.ownedBy(tenant) {
			hosts = appendUnique(hosts, route.Host)
		}
	}
	return hosts
}

// GeneralHosts are the hosts of the general routes, which every tenant trusts.
func (r Routes) GeneralHosts() []string {
	hosts := []string{}
	for _, route := range r.Routes {
		if route.isGeneral() {
			hosts = appendUnique(hosts, route.Host)
		}
	}
	return hosts
}

// CloudCommon are the general hosts followed by the common hosts. Only the full trusted hosts list reports the common
// hosts; the list of a single tenant does not, as in site-management.
func (r Routes) CloudCommon() []string {
	hosts := r.GeneralHosts()
	for _, host := range r.Common {
		hosts = appendUnique(hosts, host)
	}
	return hosts
}

// URL is the address of the route with the given scheme. A path always ends with a slash, the way site-management built
// it, so a route without a path is "scheme://host/".
func (r Route) URL(protocol string) string {
	path := strings.TrimPrefix(strings.ReplaceAll(r.Path+"/", "//", "/"), "/")
	return fmt.Sprintf("%s://%s/%s", protocol, r.Host, path)
}

// HostOf returns the host of an address that may carry a scheme and a path, or "" when it cannot be parsed. An address
// without a scheme is read as https, as site-management read it, so "a.example.com" and "https://a.example.com/" are the
// same host.
func HostOf(address string) string {
	if !strings.HasPrefix(address, "http://") && !strings.HasPrefix(address, "https://") {
		address = "https://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
