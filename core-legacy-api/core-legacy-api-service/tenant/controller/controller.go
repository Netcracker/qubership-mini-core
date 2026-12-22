package controller

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	routeservice "github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes/service"
)

// logger is the package's only logger.
var logger = logging.GetLogger("tenant-controller")

// TenantStore is what the handlers read from: the store of the current tenants, whichever one the caller wires.
type TenantStore interface {
	List() []*model.Tenant
	ByExternalID(id string) (*model.Tenant, bool)
	ByDNS(value string) (*model.Tenant, bool)
}

// Service is one entry of a tenant's services list. ID identifies the service: the Control Panel matches it against the
// service name (for example "service-portal") to find the URL of a portal.
type Service struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// TenantView is the tenant-manager response shape. It adds the route data that site-management used to provide:
// the tenant's services and trusted hosts.
type TenantView struct {
	model.Tenant
	Services []Service `json:"services"`
	Routes   []string  `json:"routes"`
}

// tenantNameNotFound is the body tenant-manager answers when its id matches no tenant.
const tenantNameNotFound = "There is no tenant with such id"

// tenantNameContentType is tenant-manager's media type for the tenant-name read: the registration controller is
// annotated with application/json, while the body is written as a raw string by JAX-RS.
const tenantNameContentType = "application/json;charset=UTF-8"

// Controller serves the read-only tenant-manager API. The route rules live in tenant/routes/service; this type only
// translates HTTP.
type Controller struct {
	tenants TenantStore
	routes  *routeservice.Service
}

func New(tenants TenantStore, routes *routeservice.Service) *Controller {
	return &Controller{tenants: tenants, routes: routes}
}

// GetTenants godoc
// @Summary Get the tenant list
// @Description Returns every tenant of the mounted tenants file. The search parameter is accepted for compatibility.
// @Description Services are included; routes=true also fills the per-tenant routes list.
// @Tags Tenant Manager
// @Produce application/json
// @Param search query string false "Ignored, accepted for compatibility"
// @Param routes query boolean false "Include the trusted hosts of each tenant"
// @Param X-Forwarded-Proto header string false "URL scheme for the services"
// @Success 200 {array} TenantView "All tenants"
// @Router /api/v4/tenant-manager/manage/tenants [get]
func (ctrl *Controller) GetTenants(c *fiber.Ctx) error {
	tenants := ctrl.tenants.List()
	includeRoutes := c.Query("routes") == "true"
	protocol := requestProtocol(c)

	views := make([]TenantView, 0, len(tenants))
	for _, tenant := range tenants {
		view, err := ctrl.view(tenant, protocol, includeRoutes)
		if err != nil {
			return routeError(c, err)
		}
		views = append(views, view)
	}
	logger.DebugC(c.UserContext(), "Returning %d tenants", len(views))
	return c.Status(http.StatusOK).JSON(views)
}

// invalidObjectID is the body tenant-manager answers when the path value is not a UUID.
type invalidObjectID struct {
	ErrorMessage string `json:"errorMessage"`
}

// GetTenantByExternalID godoc
// @Summary Get one tenant
// @Description Returns the tenant whose externalId equals the path value. The parameter is named objectId and parsed as a
// @Description UUID for compatibility with tenant-manager. The response carries the tenant's services and trusted hosts.
// @Description The tenant data itself carries no objectId.
// @Tags Tenant Manager
// @Produce application/json
// @Param objectId path string true "Tenant externalId"
// @Param X-Forwarded-Proto header string false "URL scheme for the services"
// @Success 200 {object} TenantView "The tenant"
// @Failure 400 {object} invalidObjectID "ObjectId is not a UUID"
// @Failure 404 {string} string "No tenant with that identifier"
// @Router /api/v4/tenant-manager/manage/tenants/{objectId} [get]
func (ctrl *Controller) GetTenantByExternalID(c *fiber.Ctx) error {
	objectID := c.Params("objectId")
	logger.DebugC(c.UserContext(), "Looking up tenant by objectId=%s", objectID)

	if _, err := uuid.Parse(objectID); err != nil {
		logger.DebugC(c.UserContext(), "ObjectId=%s is not a UUID", objectID)
		return c.Status(http.StatusBadRequest).
			JSON(invalidObjectID{ErrorMessage: fmt.Sprintf("ObjectId = %s is not valid", objectID)})
	}

	tenant, found := ctrl.tenants.ByExternalID(objectID)
	if !found {
		logger.DebugC(c.UserContext(), "No tenant with objectId=%s", objectID)
		c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
		return c.Status(http.StatusNotFound).
			SendString(fmt.Sprintf("Tenant with objectId = %s was not found", objectID))
	}

	view, err := ctrl.view(tenant, requestProtocol(c), true)
	if err != nil {
		return routeError(c, err)
	}
	return c.Status(http.StatusOK).JSON(view)
}

// FindTenantIDByDNS godoc
// @Summary Find a tenant identifier by name
// @Description Returns the externalId of the tenant whose name equals the dns parameter, ignoring case. Answers 404 with
// @Description an empty body when nothing matches or the tenant has no externalId.
// @Tags Tenant Manager
// @Produce plain
// @Param dns query string false "Tenant name"
// @Success 200 {string} string "Tenant externalId"
// @Failure 404 {string} string ""
// @Router /api/v4/tenant-manager/registration/tenants [get]
func (ctrl *Controller) FindTenantIDByDNS(c *fiber.Ctx) error {
	dns := c.Query("dns")
	if dns == "" {
		logger.DebugC(c.UserContext(), "No dns parameter supplied")
		return sendEmptyNotFound(c)
	}

	tenant, found := ctrl.tenants.ByDNS(dns)
	if !found || tenant.ExternalID == "" {
		logger.DebugC(c.UserContext(), "No tenant found for dns=%s", dns)
		return sendEmptyNotFound(c)
	}

	c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
	return c.Status(http.StatusOK).SendString(tenant.ExternalID)
}

// DeprecatedDomainName godoc
// @Summary Deprecated domainName endpoint
// @Description Always answers 410 Gone: domainName is deprecated and no longer supported.
// @Tags Tenant Manager
// @Produce application/json
// @Param id path string true "Tenant externalId"
// @Failure 410 {object} map[string]string "domainName is deprecated and no longer supported"
// @Router /api/v4/tenant-manager/registration/tenants/{id}/domainName [get]
func (ctrl *Controller) DeprecatedDomainName(c *fiber.Ctx) error {
	return c.Status(http.StatusGone).JSON(fiber.Map{"error": "domainName is deprecated and no longer supported"})
}

// GetTenantNameByExternalID godoc
// @Summary Get a tenant name
// @Description Returns the name of the tenant whose externalId equals the path value, as tenant-manager does: the bare
// @Description name under a JSON content type, not a JSON string. A value that is not a UUID, as well as one that
// @Description matches no tenant, answers 404, because tenant-manager rejects a malformed path value before its handler.
// @Tags Tenant Manager
// @Produce application/json
// @Param id path string true "Tenant externalId"
// @Success 200 {string} string "Tenant name"
// @Failure 404 {string} string "There is no tenant with such id"
// @Router /api/v4/tenant-manager/registration/tenants/{id}/name [get]
func (ctrl *Controller) GetTenantNameByExternalID(c *fiber.Ctx) error {
	id := c.Params("id")
	logger.DebugC(c.UserContext(), "Looking up tenant name by id=%s", id)

	tenant, found := ctrl.tenants.ByExternalID(id)
	c.Set(fiber.HeaderContentType, tenantNameContentType)
	if !found {
		logger.DebugC(c.UserContext(), "No tenant with id=%s", id)
		return c.Status(http.StatusNotFound).SendString(tenantNameNotFound)
	}

	return c.Status(http.StatusOK).SendString(tenant.Name)
}

func (ctrl *Controller) view(tenant *model.Tenant, protocol string, includeRoutes bool) (TenantView, error) {
	data, err := ctrl.routes.View(tenant.ExternalID, protocol, includeRoutes)
	if err != nil {
		return TenantView{}, err
	}
	return TenantView{
		Tenant:   *tenant,
		Services: toServices(data.Services),
		Routes:   data.Routes,
	}, nil
}

func toServices(entries []routeservice.Entry) []Service {
	services := make([]Service, 0, len(entries))
	for _, entry := range entries {
		services = append(services, Service{ID: entry.ID, Name: entry.Name, URL: entry.URL})
	}
	return services
}

func requestProtocol(c *fiber.Ctx) string {
	return forwardedProtocol(c.Get("X-Forwarded-Proto"))
}

func forwardedProtocol(header string) string {
	return strings.TrimSpace(strings.Split(strings.ToLower(header), ",")[0])
}

func routeError(c *fiber.Ctx, err error) error {
	logger.Errorf("Cannot serve tenant route data: %v", err)
	return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
}

// sendEmptyNotFound answers 404 with no body at all. SendString is used rather than SendStatus, which would write the
// status text "Not Found" into the body.
func sendEmptyNotFound(c *fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
	return c.Status(http.StatusNotFound).SendString("")
}
