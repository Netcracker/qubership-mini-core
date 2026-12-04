package site

import (
	"fmt"
	"strings"
)

// Service is one entry of a services list. ID is the service's identity: the Control Panel matches it against the service
// name (for example "service-portal") to find the URL of a portal, so it is part of the answer.
type Service struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Realm is the hosts of one tenant: its own routes and the general ones.
type Realm struct {
	Routes []string `json:"routes"`
}

// Realms is the answer of the trusted hosts list: the hosts every tenant trusts.
type Realms struct {
	CloudCommon []string `json:"cloud-common"`
}

// Scheme is a tenant's route scheme: the hosts of each service the tenant sees, under the default site. The tenantId
// identifies the scheme. The other fields of the scheme were read by no caller, so they are not returned.
type Scheme struct {
	TenantID string                         `json:"tenantId"`
	Sites    map[string]map[string][]string `json:"sites"`
}

// ClusterRoute is a route in the shape of a cluster route, which is what the openshift-routes callers read.
type ClusterRoute struct {
	Metadata ClusterRouteMetadata `json:"metadata"`
	Spec     ClusterRouteSpec     `json:"spec"`
}

type ClusterRouteMetadata struct {
	Name        string            `json:"name"`
	Annotations map[string]string `json:"annotations"`
}

type ClusterRouteSpec struct {
	Host string `json:"host"`
	Path string `json:"path"`
}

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
	// Common are the hosts of common-external-routes.json, which the repository reads from the tenant-manager-configs
	// ConfigMap for each request. They are trusted for every tenant, as the general hosts are. They are not in the file.
	Common []string `json:"-"`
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

// TrustedHosts are the tenant's own hosts followed by the general ones, without duplicates.
func (r Routes) TrustedHosts(tenant string) []string {
	hosts := r.TenantHosts(tenant)
	for _, host := range r.GeneralHosts() {
		hosts = appendUnique(hosts, host)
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

// HostsByService groups the hosts of the given routes by service ID, without duplicates.
func HostsByService(routes []Route) map[string][]string {
	hosts := map[string][]string{}
	for _, route := range routes {
		hosts[route.ID] = appendUnique(hosts[route.ID], route.Host)
	}
	return hosts
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
