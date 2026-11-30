package tenant

import (
	"fmt"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
)

// SnapshotSource is the part of the store the controller reads.
type SnapshotSource interface {
	Snapshot() *Snapshot
}

// Controller serves the read-only tenant-manager API.
type Controller struct {
	source SnapshotSource
	logger logging.Logger
}

func NewController(source SnapshotSource) *Controller {
	return &Controller{source: source, logger: logging.GetLogger("TenantController")}
}

// GetTenants godoc
// @Summary Get the tenant list
// @Description Returns every tenant of the mounted tenants file. The search and routes parameters are accepted for
// @Description compatibility and do not filter the response: every tenant is reported as ACTIVE.
// @Tags Tenant Manager
// @Produce application/json
// @Param search query string false "Ignored, accepted for compatibility"
// @Param routes query boolean false "Ignored, accepted for compatibility"
// @Success 200 {array} Tenant "All tenants"
// @Router /api/v4/tenant-manager/manage/tenants [get]
func (ctrl *Controller) GetTenants(c *fiber.Ctx) error {
	tenants := ctrl.source.Snapshot().List()
	ctrl.logger.DebugC(c.UserContext(), "Returning %d tenants", len(tenants))
	return c.Status(http.StatusOK).JSON(tenants)
}

// GetTenantByExternalID godoc
// @Summary Get one tenant
// @Description Returns the tenant whose externalId equals the path value. The parameter is named objectId and parsed as a
// @Description UUID for compatibility with tenant-manager; the tenant data itself carries no objectId.
// @Tags Tenant Manager
// @Produce application/json
// @Param objectId path string true "Tenant externalId"
// @Success 200 {object} Tenant "The tenant"
// @Failure 400 {string} string "ObjectId is not a UUID"
// @Failure 404 {string} string "No tenant with that identifier"
// @Router /api/v4/tenant-manager/manage/tenants/{objectId} [get]
func (ctrl *Controller) GetTenantByExternalID(c *fiber.Ctx) error {
	objectID := c.Params("objectId")
	ctrl.logger.DebugC(c.UserContext(), "Looking up tenant by objectId=%s", objectID)

	if _, err := uuid.Parse(objectID); err != nil {
		ctrl.logger.DebugC(c.UserContext(), "ObjectId=%s is not a UUID", objectID)
		c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		return c.Status(http.StatusBadRequest).
			SendString(fmt.Sprintf(`{"errorMessage": "ObjectId = %s is not valid"}`, objectID))
	}

	tenant, found := ctrl.source.Snapshot().ByExternalID(objectID)
	if !found {
		ctrl.logger.DebugC(c.UserContext(), "No tenant with objectId=%s", objectID)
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
		ctrl.logger.DebugC(c.UserContext(), "No dns parameter supplied")
		return sendEmptyNotFound(c)
	}

	tenant, found := ctrl.source.Snapshot().ByDNS(dns)
	if !found || tenant.ExternalID == nil {
		ctrl.logger.DebugC(c.UserContext(), "No tenant found for dns=%s", dns)
		return sendEmptyNotFound(c)
	}

	c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
	return c.Status(http.StatusOK).SendString(*tenant.ExternalID)
}

// sendEmptyNotFound answers 404 with no body at all. SendString is used rather than SendStatus, which would write the
// status text "Not Found" into the body.
func sendEmptyNotFound(c *fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, fiber.MIMETextPlainCharsetUTF8)
	return c.Status(http.StatusNotFound).SendString("")
}
