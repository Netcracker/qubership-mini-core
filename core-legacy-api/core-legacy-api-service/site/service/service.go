package service

import (
	"net/http"
	"strings"

	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/site"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant"
)

var logger = logging.GetLogger("SiteService")

const (
	defaultSite = "default"

	publicGatewayID    = "public-gateway-service"
	identityProviderID = "identity-provider"

	tenantAnnotation = "netcracker.cloud/tenant.service.tenant.id"
	generalTenant    = "GENERAL"

	serviceNamePrefix    = "tenant-"
	serviceNameMaxLength = 63
)

// Tenants is the part of the tenant store that the API reads.
type Tenants interface {
	ByExternalID(id string) (tenant.Tenant, bool)
}

// RouteRepository supplies the route configuration. The file-backed repository is the current implementation; the
// tenant-manager store can replace it once that store holds routes.
type RouteRepository interface {
	Load() (site.Routes, error)
}

// Query is the input of annotated-routes and identity-provider-route. Protocol is the async query parameter, which those
// callers use as the URL scheme. IgnoreMissing serves an unknown tenant the general services.
type Query struct {
	TenantID      string
	Protocol      string
	IgnoreMissing bool
}

// Error is a failed request that the controller turns into a response.
type Error struct {
	Status  int
	Message string
	// Plain answers text/plain instead of the JSON error object. Current services used a plain body for an unknown tenant.
	Plain bool
}

func (e *Error) Error() string {
	return e.Message
}

// Service holds the site-management rules: which routes a tenant sees, how a service list or a route scheme is built,
// and what an unknown tenant answers. It reads the route configuration through the repository and the tenants through
// the shared store; the controller only translates HTTP.
type Service struct {
	repository RouteRepository
	tenants    Tenants
	protocol   string
}

// New returns the site-management service. repository is the route configuration source (currently the files the chart
// mounts, later the tenant-manager store); protocol is the default URL scheme.
func New(repository RouteRepository, tenants Tenants, protocol string) *Service {
	return &Service{repository: repository, tenants: tenants, protocol: protocol}
}

// TrustedHosts returns the hosts every tenant trusts: the general hosts and the common hosts.
func (s *Service) TrustedHosts() (site.Realms, error) {
	routes, err := s.load()
	if err != nil {
		return site.Realms{}, err
	}
	return site.Realms{CloudCommon: routes.CloudCommon()}, nil
}

// TenantTrustedHosts returns the tenant's own hosts followed by the general ones. An unknown tenant is a 500, as in
// site-management.
func (s *Service) TenantTrustedHosts(tenantID string) (site.Realm, error) {
	routes, err := s.load()
	if err != nil {
		return site.Realm{}, err
	}
	t, found := s.tenants.ByExternalID(tenantID)
	if !found {
		return site.Realm{}, &Error{Status: http.StatusInternalServerError, Message: notPresent(tenantID)}
	}
	return site.Realm{Routes: routes.TrustedHosts(t.ExternalID)}, nil
}

// AnnotatedRoutes returns the tenant's services and the general ones as URLs.
func (s *Service) AnnotatedRoutes(query Query) ([]site.Service, error) {
	return s.tenantServices(query)
}

// IdentityProviderRoute returns the identity-provider entry. The identity provider is reached through the public gateway,
// so its URL is the public gateway's URL (empty when the tenant has no such service).
func (s *Service) IdentityProviderRoute(query Query) ([]site.Service, error) {
	services, err := s.tenantServices(query)
	if err != nil {
		return nil, err
	}

	url := ""
	for _, service := range services {
		if service.ID == publicGatewayID {
			url = service.URL
			break
		}
	}
	return []site.Service{{ID: identityProviderID, Name: "Identity Provider", URL: url}}, nil
}

// CurrentServices returns the services of the tenant in the Tenant header, or the general services without it. The scheme
// is the first X-Forwarded-Proto value, else the default. An unknown tenant is a plain-text 500, as in site-management.
func (s *Service) CurrentServices(tenantID, forwardedProto string) ([]site.Service, error) {
	routes, err := s.load()
	if err != nil {
		return nil, err
	}

	owner := ""
	if tenantID != "" {
		t, found := s.tenants.ByExternalID(tenantID)
		if !found {
			return nil, &Error{Status: http.StatusInternalServerError, Message: notPresent(tenantID), Plain: true}
		}
		owner = t.ExternalID
	}

	return toServices(routes.For(owner), forwardedProtocol(forwardedProto, s.protocol)), nil
}

// TenantRoutes returns the route scheme of one tenant.
func (s *Service) TenantRoutes(tenantID string, mergeGeneral bool) (site.Scheme, error) {
	routes, err := s.load()
	if err != nil {
		return site.Scheme{}, err
	}

	t, found := s.tenants.ByExternalID(tenantID)
	if !found {
		return site.Scheme{}, &Error{Status: http.StatusNotFound, Message: notPresent(tenantID)}
	}
	return newScheme(t, visibleRoutes(routes, t.ExternalID, mergeGeneral)), nil
}

// ServiceName returns the service name of the tenant in the Tenant header.
func (s *Service) ServiceName(tenantID string) (string, error) {
	if tenantID == "" {
		return "", &Error{Status: http.StatusBadRequest, Message: "Tenant id is not specified"}
	}
	t, found := s.tenants.ByExternalID(tenantID)
	if !found {
		return "", &Error{Status: http.StatusInternalServerError, Message: notPresent(tenantID)}
	}
	return serviceName(t), nil
}

// OpenshiftRoutes returns every route in the shape of a cluster route.
func (s *Service) OpenshiftRoutes() ([]site.ClusterRoute, error) {
	routes, err := s.load()
	if err != nil {
		return nil, err
	}

	result := make([]site.ClusterRoute, 0, len(routes.Routes))
	for _, route := range routes.Routes {
		owner := route.Tenant
		if route.Tenant == "" {
			owner = generalTenant
		}
		result = append(result, site.ClusterRoute{
			Metadata: site.ClusterRouteMetadata{
				Name:        route.ID,
				Annotations: map[string]string{tenantAnnotation: owner},
			},
			Spec: site.ClusterRouteSpec{Host: route.Host, Path: route.Path},
		})
	}
	return result, nil
}

// PublicServices is always an empty list: the service has no view of cluster services.
func (s *Service) PublicServices() []site.Service {
	return []site.Service{}
}

// tenantServices is the shared part of annotated-routes and identity-provider-route: find the tenant and build its services.
func (s *Service) tenantServices(query Query) ([]site.Service, error) {
	routes, err := s.load()
	if err != nil {
		return nil, err
	}

	if query.TenantID == "" {
		return nil, &Error{Status: http.StatusBadRequest, Message: "No tenantId specified"}
	}

	owner := ""
	if t, found := s.tenants.ByExternalID(query.TenantID); found {
		owner = t.ExternalID
	} else if !query.IgnoreMissing {
		return nil, &Error{Status: http.StatusNotFound, Message: notPresent(query.TenantID)}
	}

	protocol := query.Protocol
	if protocol == "" {
		protocol = s.protocol
	}
	return toServices(routes.For(owner), protocol), nil
}

// load reads the route configuration. A failure to read or parse it answers 500, as any failure to build an answer did in
// site-management.
func (s *Service) load() (site.Routes, error) {
	routes, err := s.repository.Load()
	if err != nil {
		logger.Errorf("Cannot load the routes configuration: %v", err)
		return site.Routes{}, &Error{Status: http.StatusInternalServerError, Message: err.Error()}
	}
	return routes, nil
}

// serviceName is the tenant's service name: "tenant-" and the tenant's name, at most 63 characters, which is how
// site-management generated it. Site-management added a counter when the name was already taken; tenant names are unique here.
func serviceName(t tenant.Tenant) string {
	name := serviceNamePrefix + strings.ToLower(t.Name)
	if len(name) > serviceNameMaxLength {
		name = name[:serviceNameMaxLength]
	}
	return name
}

// newScheme describes the tenant with the routes it is given.
func newScheme(t tenant.Tenant, visible []site.Route) site.Scheme {
	return site.Scheme{TenantID: t.ExternalID, Sites: map[string]map[string][]string{defaultSite: site.HostsByService(visible)}}
}

// visibleRoutes are the routes a scheme lists for the tenant: its own and the general ones, or only its own when the
// caller passes mergeGeneral=false.
func visibleRoutes(routes site.Routes, tenantID string, mergeGeneral bool) []site.Route {
	if !mergeGeneral {
		return routes.Own(tenantID)
	}
	return routes.For(tenantID)
}

func toServices(routes []site.Route, protocol string) []site.Service {
	services := make([]site.Service, 0, len(routes))
	for _, route := range routes {
		services = append(services, site.Service{ID: route.ID, Name: route.Name, URL: route.URL(protocol)})
	}
	return services
}

func notPresent(tenantID string) string {
	return "Tenant " + tenantID + " is not present in database"
}

// forwardedProtocol is the first X-Forwarded-Proto value, lower-cased, else the default.
func forwardedProtocol(header, fallback string) string {
	protocol := strings.TrimSpace(strings.Split(strings.ToLower(header), ",")[0])
	if protocol == "" {
		return fallback
	}
	return protocol
}
