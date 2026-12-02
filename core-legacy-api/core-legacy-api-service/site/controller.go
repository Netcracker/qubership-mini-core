package site

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant"
)

const (
	basePath = "/api/v1"
	// gatewayPrefix is the path the gateways publish the API under; the service serves it unchanged.
	gatewayPrefix = "/api/v1/site-management"
	// tenantManagerNameAlias is the tenant-manager path that consumers use for the service name of the calling tenant.
	tenantManagerNameAlias = "/api/v4/tenant-manager/manage/tenants/current/service/name"

	// defaultSite is the only site. Site-management could hold several per tenant; tenants here have one.
	defaultSite = "default"

	publicGatewayID    = "public-gateway-service"
	identityProviderID = "identity-provider"

	tenantAnnotation = "netcracker.cloud/tenant.service.tenant.id"
	generalTenant    = "GENERAL"
)

// Tenants is the part of the tenant store that the API reads.
type Tenants interface {
	List() []tenant.Tenant
	ByExternalID(id string) (tenant.Tenant, bool)
}

// Controller serves the read-only site-management API from the routes file and the tenants snapshot.
type Controller struct {
	path       string
	commonPath string
	protocol   string
	tenants    Tenants
	logger     logging.Logger
}

// NewController returns a controller that reads the routes file at path and the common hosts at commonPath on every
// request, so a changed ConfigMap is served as soon as the kubelet has published it. protocol is the URL scheme used when a
// request does not name one.
func NewController(path, commonPath, protocol string, tenants Tenants) *Controller {
	return &Controller{path: path, commonPath: commonPath, protocol: protocol, tenants: tenants,
		logger: logging.GetLogger("SiteController")}
}

// Register adds the endpoints under both paths they are reached by. The public gateway publishes them as
// /api/v1/site-management/... and the gateway routes send that path to this service unchanged; a caller that uses the
// site-management Service directly, such as a composite satellite, sends /api/v1/... Both are served, so no route
// rewrites a prefix. The tenant-manager name alias is served at its own path.
//
// The specific routes come first and the catch-alls last: Fiber answers a request with the first route that matches, and
// a catch-all registered earlier would answer every path below its prefix. Some paths have three segments, like
// config-server's /:application/:profile/:label, so these routes are registered before the config-server routes.
func (ctrl *Controller) Register(app *fiber.App) {
	for _, prefix := range []string{basePath, gatewayPrefix} {
		app.Get(prefix+"/trusted-hosts", ctrl.withRoutes(ctrl.GetTrustedHosts))
		app.Get(prefix+"/trusted-hosts/:tenantId", ctrl.withRoutes(ctrl.GetTenantTrustedHosts))
		app.Get(prefix+"/annotated-routes", ctrl.withRoutes(ctrl.GetAnnotatedRoutes))
		app.Get(prefix+"/identity-provider-route", ctrl.withRoutes(ctrl.GetIdentityProviderRoute))
		app.Get(prefix+"/tenants/current/services", ctrl.withRoutes(ctrl.GetCurrentServices))
		app.Get(prefix+"/tenants/current/service/name", ctrl.GetServiceName)
		app.Get(prefix+"/routes", ctrl.withRoutes(ctrl.GetRoutes))
		app.Get(prefix+"/routes/:tenantId", ctrl.withRoutes(ctrl.GetTenantRoutes))
		app.Get(prefix+"/routes/:tenantId/site", ctrl.withRoutes(ctrl.GetSite))
		app.Get(prefix+"/search", ctrl.withRoutes(ctrl.Search))
		app.Get(prefix+"/openshift-routes", ctrl.withRoutes(ctrl.GetOpenshiftRoutes))
		app.Get(prefix+"/public-services", ctrl.GetPublicServices)
	}
	app.Get(tenantManagerNameAlias, ctrl.GetServiceName)

	// Any other path under either prefix is a site-management endpoint this API does not provide. Without this, a path with
	// three segments such as /api/v1/validate would fall through to config-server's /:application/:profile/:label and be
	// answered with 200 and an empty environment for an application called "api".
	for _, prefix := range []string{basePath, gatewayPrefix} {
		app.Get(prefix+"/*", ctrl.NotProvided)
	}
}

// withRoutes reads the routes file for a handler. A file that cannot be read or parsed answers 500, as any failure to
// build an answer did in site-management.
func (ctrl *Controller) withRoutes(handler func(fiber.Ctx, Routes) error) fiber.Handler {
	return func(c fiber.Ctx) error {
		routes, err := Load(ctrl.path)
		if err != nil {
			ctrl.logger.ErrorC(c.Context(), "Cannot load the routes file: %v", err)
			return respondWithError(c, http.StatusInternalServerError, err.Error())
		}
		routes.Common, err = LoadCommon(ctrl.commonPath)
		if err != nil {
			ctrl.logger.ErrorC(c.Context(), "Cannot load the common hosts: %v", err)
			return respondWithError(c, http.StatusInternalServerError, err.Error())
		}
		return handler(c, routes)
	}
}

// Service is one entry of a services list. ID is the service's identity inside the API and is not part of the answer.
type Service struct {
	ID   string `json:"-"`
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

// GetTrustedHosts godoc
// @Summary Get the hosts every tenant trusts
// @Description Returns cloud-common: the hosts of the general routes and the common hosts of the routes file. The
// @Description showAllTenants parameter is accepted and ignored. Per-tenant hosts are at /trusted-hosts/{tenantId}.
// @Tags Site Management
// @Produce application/json
// @Success 200 {object} Realms
// @Router /api/v1/trusted-hosts [get]
func (ctrl *Controller) GetTrustedHosts(c fiber.Ctx, routes Routes) error {
	return c.Status(http.StatusOK).JSON(Realms{CloudCommon: routes.CloudCommon()})
}

// GetTenantTrustedHosts godoc
// @Summary Get the trusted hosts of one tenant
// @Description Returns the tenant's own hosts followed by the general ones. An unknown tenant answers 500, as it did in
// @Description site-management.
// @Tags Site Management
// @Produce application/json
// @Param tenantId path string true "Tenant externalId"
// @Success 200 {object} Realm
// @Failure 500 {object} map[string]string
// @Router /api/v1/trusted-hosts/{tenantId} [get]
func (ctrl *Controller) GetTenantTrustedHosts(c fiber.Ctx, routes Routes) error {
	id := c.Params("tenantId")
	t, found := ctrl.tenants.ByExternalID(id)
	if !found {
		return respondWithError(c, http.StatusInternalServerError, notPresent(id))
	}

	hosts := routes.TenantHosts(t.ExternalID)
	for _, host := range routes.GeneralHosts() {
		hosts = appendUnique(hosts, host)
	}
	return c.Status(http.StatusOK).JSON(Realm{Routes: hosts})
}

// GetAnnotatedRoutes godoc
// @Summary Get the services of one tenant
// @Description Returns the tenant's services and the general ones as URLs. The scheme is taken from the async parameter,
// @Description not from protocol, because site-management's callers send it that way. With ignoreMissing=true an unknown
// @Description tenant gets the general services.
// @Tags Site Management
// @Produce application/json
// @Param tenantId query string true "Tenant externalId"
// @Param async query string false "URL scheme, default from CLOUD_PROTOCOL"
// @Param ignoreMissing query boolean false "Serve an unknown tenant the general services"
// @Success 200 {array} Service
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/annotated-routes [get]
func (ctrl *Controller) GetAnnotatedRoutes(c fiber.Ctx, routes Routes) error {
	services, failure := ctrl.tenantServices(c, routes)
	if failure != nil {
		return respondWithError(c, failure.status, failure.message)
	}
	return c.Status(http.StatusOK).JSON(services)
}

// GetIdentityProviderRoute godoc
// @Summary Get the identity-provider URL
// @Description Takes the same parameters as annotated-routes. The identity provider is reached through the public
// @Description gateway, so its URL is the public gateway's URL (empty when the tenant has no such service).
// @Tags Site Management
// @Produce application/json
// @Param tenantId query string true "Tenant externalId"
// @Param async query string false "URL scheme, default from CLOUD_PROTOCOL"
// @Param ignoreMissing query boolean false "Serve an unknown tenant the general services"
// @Success 200 {array} Service
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/identity-provider-route [get]
func (ctrl *Controller) GetIdentityProviderRoute(c fiber.Ctx, routes Routes) error {
	services, failure := ctrl.tenantServices(c, routes)
	if failure != nil {
		return respondWithError(c, failure.status, failure.message)
	}

	url := ""
	for _, service := range services {
		if service.ID == publicGatewayID {
			url = service.URL
			break
		}
	}
	return c.Status(http.StatusOK).JSON([]Service{{ID: identityProviderID, Name: "Identity Provider", URL: url}})
}

// GetCurrentServices godoc
// @Summary Get the services of the calling tenant
// @Description The tenant is the externalId in the Tenant header; without it the general services are returned. The
// @Description scheme is the first X-Forwarded-Proto value, else the default. An unknown tenant answers 500 with a plain
// @Description text body.
// @Tags Site Management
// @Produce application/json
// @Param Tenant header string false "Tenant externalId"
// @Param X-Forwarded-Proto header string false "URL scheme"
// @Success 200 {array} Service
// @Failure 500 {string} string
// @Router /api/v1/tenants/current/services [get]
func (ctrl *Controller) GetCurrentServices(c fiber.Ctx, routes Routes) error {
	owner := ""
	if id := c.Get("Tenant"); id != "" {
		t, found := ctrl.tenants.ByExternalID(id)
		if !found {
			c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
			return c.Status(http.StatusInternalServerError).SendString(notPresent(id))
		}
		owner = t.ExternalID
	}

	protocol := strings.TrimSpace(strings.Split(strings.ToLower(c.Get("X-Forwarded-Proto")), ",")[0])
	if protocol == "" {
		protocol = ctrl.protocol
	}
	return c.Status(http.StatusOK).JSON(toServices(routes.For(owner), protocol))
}

// Scheme is a tenant's route scheme: the hosts of each service the tenant sees, under the default site. The tenantId
// identifies the scheme in a list or a search. The other fields of the scheme were read by no caller, so they are not
// returned.
type Scheme struct {
	TenantID string                         `json:"tenantId"`
	Sites    map[string]map[string][]string `json:"sites"`
}

const (
	serviceNamePrefix    = "tenant-"
	serviceNameMaxLength = 63
)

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
func newScheme(t tenant.Tenant, visible []Route) Scheme {
	hosts := map[string][]string{}
	for _, route := range visible {
		hosts[route.ID] = appendUnique(hosts[route.ID], route.Host)
	}

	return Scheme{TenantID: t.ExternalID, Sites: map[string]map[string][]string{defaultSite: hosts}}
}

// visibleTo are the routes a scheme lists for the tenant: its own and the general ones, or only its own when the caller
// passes mergeGeneral=false.
func visibleTo(c fiber.Ctx, routes Routes, tenantID string) []Route {
	if c.Query("mergeGeneral") == "false" {
		return routes.Own(tenantID)
	}
	return routes.For(tenantID)
}

// hasHost reports whether one of the routes is on the host, ignoring case.
func hasHost(routes []Route, host string) bool {
	for _, route := range routes {
		if strings.EqualFold(HostOf(route.Host), host) {
			return true
		}
	}
	return false
}

// GetRoutes godoc
// @Summary Get the route schemes of all tenants
// @Description Returns the route scheme of every tenant that has an externalId. The general routes are merged in unless
// @Description mergeGeneral is false.
// @Tags Site Management
// @Produce application/json
// @Param mergeGeneral query boolean false "Merge the general routes into each scheme, default true"
// @Success 200 {array} Scheme
// @Router /api/v1/routes [get]
func (ctrl *Controller) GetRoutes(c fiber.Ctx, routes Routes) error {
	schemes := []Scheme{}
	for _, t := range ctrl.tenants.List() {
		if t.ExternalID != "" {
			schemes = append(schemes, newScheme(t, visibleTo(c, routes, t.ExternalID)))
		}
	}
	return c.Status(http.StatusOK).JSON(schemes)
}

// GetTenantRoutes godoc
// @Summary Get the route scheme of one tenant
// @Description Returns the tenant with its hosts per service, without a scheme, under the default site. The general routes
// @Description are merged in unless mergeGeneral is false. The site parameter is accepted and ignored: there is one site.
// @Tags Site Management
// @Produce application/json
// @Param tenantId path string true "Tenant externalId"
// @Param mergeGeneral query boolean false "Merge the general routes into the scheme, default true"
// @Success 200 {object} Scheme
// @Failure 404 {object} map[string]string
// @Router /api/v1/routes/{tenantId} [get]
func (ctrl *Controller) GetTenantRoutes(c fiber.Ctx, routes Routes) error {
	id := c.Params("tenantId")
	t, found := ctrl.tenants.ByExternalID(id)
	if !found {
		return respondWithError(c, http.StatusNotFound, notPresent(id))
	}
	return c.Status(http.StatusOK).JSON(newScheme(t, visibleTo(c, routes, t.ExternalID)))
}

// GetSite godoc
// @Summary Get the site of a URL
// @Description Answers the name of the site on which the tenant has the host in the url header, as plain text. There is
// @Description one site, so the answer is "default" or 404. The header may carry a scheme and a path.
// @Tags Site Management
// @Produce plain
// @Param tenantId path string true "Tenant externalId"
// @Param url header string true "Host to look for"
// @Param mergeGeneral query boolean false "Look in the general routes too, default true"
// @Success 200 {string} string "default"
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /api/v1/routes/{tenantId}/site [get]
func (ctrl *Controller) GetSite(c fiber.Ctx, routes Routes) error {
	address := c.Get("url")
	if address == "" {
		return respondWithError(c, http.StatusBadRequest, "URL is not specified")
	}
	id := c.Params("tenantId")
	t, found := ctrl.tenants.ByExternalID(id)
	if !found {
		return respondWithError(c, http.StatusInternalServerError, notPresent(id))
	}
	if !hasHost(visibleTo(c, routes, t.ExternalID), HostOf(address)) {
		return respondWithError(c, http.StatusNotFound, "Site not found")
	}
	return c.Status(http.StatusOK).SendString(defaultSite)
}

// Search godoc
// @Summary Find the tenants that have a host
// @Description Returns the route scheme of every tenant that has the host among its own routes, ignoring case. The host may
// @Description carry a scheme and a path. The general routes are not searched.
// @Tags Site Management
// @Produce application/json
// @Param host query string true "Host to look for"
// @Success 200 {array} Scheme
// @Failure 400 {object} map[string]string
// @Router /api/v1/search [get]
func (ctrl *Controller) Search(c fiber.Ctx, routes Routes) error {
	address := c.Query("host")
	if address == "" {
		return respondWithError(c, http.StatusBadRequest, "No host specified")
	}
	host := HostOf(address)
	if host == "" {
		return respondWithError(c, http.StatusBadRequest, "Host format is not valid")
	}

	result := []Scheme{}
	for _, t := range ctrl.tenants.List() {
		if t.ExternalID == "" {
			continue
		}
		if own := routes.Own(t.ExternalID); hasHost(own, host) {
			result = append(result, newScheme(t, own))
		}
	}
	return c.Status(http.StatusOK).JSON(result)
}

// GetServiceName godoc
// @Summary Get the service name of the calling tenant
// @Description The tenant is the externalId in the Tenant header. The name is "tenant-" and the tenant's name, at most 63
// @Description characters. It is also served under /api/v4/tenant-manager/manage/tenants/current/service/name.
// @Tags Site Management
// @Produce application/json
// @Param Tenant header string true "Tenant externalId"
// @Success 200 {string} string
// @Failure 400 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Router /api/v1/tenants/current/service/name [get]
func (ctrl *Controller) GetServiceName(c fiber.Ctx) error {
	id := c.Get("Tenant")
	if id == "" {
		return respondWithError(c, http.StatusBadRequest, "Tenant id is not specified")
	}
	t, found := ctrl.tenants.ByExternalID(id)
	if !found {
		return respondWithError(c, http.StatusInternalServerError, notPresent(id))
	}
	return c.Status(http.StatusOK).JSON(serviceName(t))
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

// GetOpenshiftRoutes godoc
// @Summary Get every route
// @Description Returns the routes of the routes file in the shape of cluster routes: the metadata name, the tenant
// @Description annotation (GENERAL for a general route), the host and the path, and no tls block. The namespace, name and
// @Description namespaces parameters are accepted and ignored.
// @Tags Site Management
// @Produce application/json
// @Success 200 {array} ClusterRoute
// @Router /api/v1/openshift-routes [get]
func (ctrl *Controller) GetOpenshiftRoutes(c fiber.Ctx, routes Routes) error {
	result := make([]ClusterRoute, 0, len(routes.Routes))
	for _, route := range routes.Routes {
		owner := route.Tenant
		if route.isGeneral() {
			owner = generalTenant
		}
		cluster := ClusterRoute{
			Metadata: ClusterRouteMetadata{
				Name:        route.ID,
				Annotations: map[string]string{tenantAnnotation: owner},
			},
			Spec: ClusterRouteSpec{Host: route.Host, Path: route.Path},
		}
		result = append(result, cluster)
	}
	return c.Status(http.StatusOK).JSON(result)
}

// GetPublicServices godoc
// @Summary Get the public services
// @Description Always an empty list: the service has no view of cluster services. No caller reads this body; the
// @Description validation tests check the status only.
// @Tags Site Management
// @Produce application/json
// @Success 200 {array} Service
// @Router /api/v1/public-services [get]
func (ctrl *Controller) GetPublicServices(c fiber.Ctx) error {
	return c.Status(http.StatusOK).JSON([]Service{})
}

// NotProvided answers 404 for a site-management endpoint that this API does not offer.
func (ctrl *Controller) NotProvided(c fiber.Ctx) error {
	return respondWithError(c, http.StatusNotFound, "This site-management endpoint is not provided")
}

type httpError struct {
	status  int
	message string
}

// tenantServices is the part of annotated-routes and identity-provider-route that finds the tenant and its services.
func (ctrl *Controller) tenantServices(c fiber.Ctx, routes Routes) ([]Service, *httpError) {
	id := c.Query("tenantId")
	if id == "" {
		return nil, &httpError{http.StatusBadRequest, "No tenantId specified"}
	}

	owner := ""
	if t, found := ctrl.tenants.ByExternalID(id); found {
		owner = t.ExternalID
	} else if c.Query("ignoreMissing") != "true" {
		return nil, &httpError{http.StatusNotFound, notPresent(id)}
	}

	// The scheme comes from the async parameter, not from protocol: callers send it that way.
	protocol := c.Query("async")
	if protocol == "" {
		protocol = ctrl.protocol
	}
	return toServices(routes.For(owner), protocol), nil
}

func toServices(routes []Route, protocol string) []Service {
	services := make([]Service, 0, len(routes))
	for _, route := range routes {
		services = append(services, Service{ID: route.ID, Name: route.Name, URL: route.URL(protocol)})
	}
	return services
}

func notPresent(tenantID string) string {
	return fmt.Sprintf("Tenant %s is not present in database", tenantID)
}

// respondWithError answers in the shape site-management used for every error.
func respondWithError(c fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": message})
}
