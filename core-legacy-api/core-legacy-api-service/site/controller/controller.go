package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/site/service"
)

const (
	basePath = "/api/v1"
	// gatewayPrefix is the path the gateways publish the API under; the service serves it unchanged.
	gatewayPrefix = "/api/v1/site-management"
	// tenantManagerNameAlias is the tenant-manager path that consumers use for the service name of the calling tenant.
	tenantManagerNameAlias = "/api/v4/tenant-manager/manage/tenants/current/service/name"
)

// Controller translates HTTP requests into service calls and writes their answers. It holds no configuration and no
// route knowledge: the service owns the rules and the repository owns the source.
type Controller struct {
	service *service.Service
}

// New returns a controller over the site-management service.
func New(siteService *service.Service) *Controller {
	return &Controller{service: siteService}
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
		app.Get(prefix+"/trusted-hosts", ctrl.GetTrustedHosts)
		app.Get(prefix+"/trusted-hosts/:tenantId", ctrl.GetTenantTrustedHosts)
		app.Get(prefix+"/annotated-routes", ctrl.GetAnnotatedRoutes)
		app.Get(prefix+"/identity-provider-route", ctrl.GetIdentityProviderRoute)
		app.Get(prefix+"/tenants/current/services", ctrl.GetCurrentServices)
		app.Get(prefix+"/tenants/current/service/name", ctrl.GetServiceName)
		app.Get(prefix+"/routes/:tenantId", ctrl.GetTenantRoutes)
		app.Get(prefix+"/openshift-routes", ctrl.GetOpenshiftRoutes)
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

// GetTrustedHosts godoc
// @Summary Get the hosts every tenant trusts
// @Description Returns cloud-common: the hosts of the general routes and the common hosts of the routes file. The
// @Description showAllTenants parameter is accepted and ignored. Per-tenant hosts are at /trusted-hosts/{tenantId}.
// @Tags Site Management
// @Produce application/json
// @Success 200 {object} site.Realms
// @Router /api/v1/trusted-hosts [get]
func (ctrl *Controller) GetTrustedHosts(c fiber.Ctx) error {
	realms, err := ctrl.service.TrustedHosts()
	if err != nil {
		return respondWithError(c, err)
	}
	return c.Status(http.StatusOK).JSON(realms)
}

// GetTenantTrustedHosts godoc
// @Summary Get the trusted hosts of one tenant
// @Description Returns the tenant's own hosts followed by the general ones. An unknown tenant answers 500, as it did in
// @Description site-management.
// @Tags Site Management
// @Produce application/json
// @Param tenantId path string true "Tenant externalId"
// @Success 200 {object} site.Realm
// @Failure 500 {object} map[string]string
// @Router /api/v1/trusted-hosts/{tenantId} [get]
func (ctrl *Controller) GetTenantTrustedHosts(c fiber.Ctx) error {
	realm, err := ctrl.service.TenantTrustedHosts(c.Params("tenantId"))
	if err != nil {
		return respondWithError(c, err)
	}
	return c.Status(http.StatusOK).JSON(realm)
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
// @Success 200 {array} site.Service
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/annotated-routes [get]
func (ctrl *Controller) GetAnnotatedRoutes(c fiber.Ctx) error {
	services, err := ctrl.service.AnnotatedRoutes(servicesQuery(c))
	if err != nil {
		return respondWithError(c, err)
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
// @Success 200 {array} site.Service
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/identity-provider-route [get]
func (ctrl *Controller) GetIdentityProviderRoute(c fiber.Ctx) error {
	services, err := ctrl.service.IdentityProviderRoute(servicesQuery(c))
	if err != nil {
		return respondWithError(c, err)
	}
	return c.Status(http.StatusOK).JSON(services)
}

// GetCurrentServices godoc
// @Summary Get the services of the calling tenant
// @Description The tenant is the externalId in the Tenant header; without it the general services are returned. The
// @Description scheme is the first X-Forwarded-Proto value, else the default. An unknown tenant answers 500 with a plain
// @Description text body. Each entry carries the service id, which the Control Panel matches against a portal name.
// @Tags Site Management
// @Produce application/json
// @Param Tenant header string false "Tenant externalId"
// @Param X-Forwarded-Proto header string false "URL scheme"
// @Success 200 {array} site.Service
// @Failure 500 {string} string
// @Router /api/v1/tenants/current/services [get]
func (ctrl *Controller) GetCurrentServices(c fiber.Ctx) error {
	services, err := ctrl.service.CurrentServices(c.Get("Tenant"), c.Get("X-Forwarded-Proto"))
	if err != nil {
		return respondWithError(c, err)
	}
	return c.Status(http.StatusOK).JSON(services)
}

// GetTenantRoutes godoc
// @Summary Get the route scheme of one tenant
// @Description Returns the tenant with its hosts per service, without a scheme, under the default site. The general routes
// @Description are merged in unless mergeGeneral is false.
// @Tags Site Management
// @Produce application/json
// @Param tenantId path string true "Tenant externalId"
// @Param mergeGeneral query boolean false "Merge the general routes into the scheme, default true"
// @Success 200 {object} site.Scheme
// @Failure 404 {object} map[string]string
// @Router /api/v1/routes/{tenantId} [get]
func (ctrl *Controller) GetTenantRoutes(c fiber.Ctx) error {
	scheme, err := ctrl.service.TenantRoutes(c.Params("tenantId"), mergeGeneral(c))
	if err != nil {
		return respondWithError(c, err)
	}
	return c.Status(http.StatusOK).JSON(scheme)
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
	name, err := ctrl.service.ServiceName(c.Get("Tenant"))
	if err != nil {
		return respondWithError(c, err)
	}
	return c.Status(http.StatusOK).JSON(name)
}

// GetOpenshiftRoutes godoc
// @Summary Get every route
// @Description Returns the routes of the routes file in the shape of cluster routes: the metadata name, the tenant
// @Description annotation (GENERAL for a general route), the host and the path, and no tls block. The namespace, name and
// @Description namespaces parameters are accepted and ignored.
// @Tags Site Management
// @Produce application/json
// @Success 200 {array} site.ClusterRoute
// @Router /api/v1/openshift-routes [get]
func (ctrl *Controller) GetOpenshiftRoutes(c fiber.Ctx) error {
	routes, err := ctrl.service.OpenshiftRoutes()
	if err != nil {
		return respondWithError(c, err)
	}
	return c.Status(http.StatusOK).JSON(routes)
}

// GetPublicServices godoc
// @Summary Get the public services
// @Description Always an empty list: the service has no view of cluster services. No caller reads this body; the
// @Description validation tests check the status only.
// @Tags Site Management
// @Produce application/json
// @Success 200 {array} site.Service
// @Router /api/v1/public-services [get]
func (ctrl *Controller) GetPublicServices(c fiber.Ctx) error {
	return c.Status(http.StatusOK).JSON(ctrl.service.PublicServices())
}

// NotProvided answers 404 for a site-management endpoint that this API does not offer.
func (ctrl *Controller) NotProvided(c fiber.Ctx) error {
	return respondWithError(c, &service.Error{
		Status:  http.StatusNotFound,
		Message: "This site-management endpoint is not provided",
	})
}

// servicesQuery reads the query parameters shared by annotated-routes and identity-provider-route.
func servicesQuery(c fiber.Ctx) service.Query {
	return service.Query{
		TenantID:      c.Query("tenantId"),
		Protocol:      c.Query("async"),
		IgnoreMissing: c.Query("ignoreMissing") == "true",
	}
}

// mergeGeneral reads the mergeGeneral query parameter, which is true unless it is exactly "false".
func mergeGeneral(c fiber.Ctx) bool {
	return c.Query("mergeGeneral") != "false"
}

// respondWithError writes the response site-management used for a failure: the JSON error object, or plain text for the
// endpoints that answered text.
func respondWithError(c fiber.Ctx, err error) error {
	response, ok := err.(*service.Error)
	if !ok {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if response.Plain {
		c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
		return c.Status(response.Status).SendString(response.Message)
	}
	return c.Status(response.Status).JSON(fiber.Map{"error": response.Message})
}
