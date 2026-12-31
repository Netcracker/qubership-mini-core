package controller

import (
	"fmt"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
)

// logger is the package's only logger.
var logger = logging.GetLogger("tenant-controller")

// TenantStore is what the handlers read from: the store of the current tenants, whichever one the caller wires.
type TenantStore interface {
	List() []*model.Tenant
	ByExternalID(id string) (*model.Tenant, bool)
	ByDNS(value string) (*model.Tenant, bool)
}

// tenantNameNotFound is the body tenant-manager answers when its id matches no tenant.
const tenantNameNotFound = "There is no tenant with such id"

// tenantNameContentType is tenant-manager's media type for the tenant-name read: the registration controller is
// annotated with application/json, while the body is written as a raw string by JAX-RS.
const tenantNameContentType = "application/json;charset=UTF-8"

// Controller serves the read-only tenant-manager API.
type Controller struct {
	tenants TenantStore
}

func New(tenants TenantStore) *Controller {
	return &Controller{tenants: tenants}
}

// GetTenants godoc
// @Summary Get the tenant list
// @Description Returns every tenant of the mounted tenants file. The search and routes parameters are accepted for
// @Description compatibility and do not filter the response: every tenant is reported as ACTIVE.
// @Tags Tenant Manager
// @Produce application/json
// @Param search query string false "Ignored, accepted for compatibility"
// @Param routes query boolean false "Ignored, accepted for compatibility"
// @Success 200 {array} model.Tenant "All tenants"
// @Router /api/v4/tenant-manager/manage/tenants [get]
func (ctrl *Controller) GetTenants(c *fiber.Ctx) error {
	tenants := ctrl.tenants.List()
	logger.DebugC(c.UserContext(), "Returning %d tenants", len(tenants))
	return c.Status(http.StatusOK).JSON(tenants)
}

// invalidObjectID is the body tenant-manager answers when the path value is not a UUID.
type invalidObjectID struct {
	ErrorMessage string `json:"errorMessage"`
}

// GetTenantByExternalID godoc
// @Summary Get one tenant
// @Description Returns the tenant whose externalId equals the path value. The parameter is named objectId and parsed as a
// @Description UUID for compatibility with tenant-manager; the tenant data itself carries no objectId.
// @Tags Tenant Manager
// @Produce application/json
// @Param objectId path string true "Tenant externalId"
// @Success 200 {object} model.Tenant "The tenant"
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

	return c.Status(http.StatusOK).JSON(tenant)
}

// FindTenantIDByDNS godoc
// @Summary Find a tenant identifier by name
// @Description Returns the externalId of the tenant whose name, or failing that whose domainName, equals the dns parameter,
// @Description ignoring case. Answers 404 with an empty body when nothing matches or the tenant has no externalId.
// @Tags Tenant Manager
// @Produce plain
// @Param dns query string false "Tenant name or domain name"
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

// SyncDefault godoc
// @Summary Trigger a tenant sync
// @Description Answers the sync trigger tenant-manager's clients send. Nothing is synced: the tenants are declared
// @Description by the mounted file, so the call only acknowledges with 200.
// @Tags Tenant Manager
// @Produce plain
// @Success 200 {string} string "OK"
// @Router /api/v4/tenant-manager/tenants/default/sync [post]
func (ctrl *Controller) SyncDefault(c *fiber.Ctx) error {
	return c.SendStatus(http.StatusOK)
}

// sendEmptyNotFound answers 404 with no body at all. SendString is used rather than SendStatus, which would write the
// status text "Not Found" into the body.
func sendEmptyNotFound(c *fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
	return c.Status(http.StatusNotFound).SendString("")
}
