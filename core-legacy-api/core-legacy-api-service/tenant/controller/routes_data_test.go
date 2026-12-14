package controller

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	routesrepository "github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes/repository"
	routeservice "github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const routeData = `{
	"tenants": [
		{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
		{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe"}
	],
	"routes": [
		{"id": "public-gateway-service", "name": "Public Gateway", "host": "pgw.example.com"},
		{"id": "domain-resolver-frontend", "host": "drf.example.com"},
		{"id": "public-gateway-service", "name": "Probe Gateway", "host": "probe-pgw.example.com",
		 "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"},
		{"id": "ui", "host": "probe-ui.example.com", "path": "/ui", "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"}
	]
}`

func newRouteTestApp(t *testing.T, tenantsContent, commonContent string) *fiber.App {
	t.Helper()
	repo := routesrepository.New(
		writeTempFile(t, "tenants.json", tenantsContent),
		writeTempFile(t, "common-external-routes.json", commonContent),
	)
	routeService := routeservice.New(repo, "https")

	app := fiber.New()
	controller := New(fakeStore(tenantsOf(t, twoTenantsJSON)), routeService)
	api := app.Group("/api/v4/tenant-manager")
	api.Get("/manage/tenants", controller.GetTenants)
	api.Get("/manage/tenants/:objectId", controller.GetTenantByExternalID)
	return app
}

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestTenantListCarriesServicesAndRoutes(t *testing.T) {
	app := newRouteTestApp(t, routeData, `["common.example.com"]`)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants?routes=true")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var tenants []struct {
		model.Tenant
		Services []Service `json:"services"`
		Routes   []string  `json:"routes"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &tenants))
	require.Len(t, tenants, 2)
	assert.Equal(t, []Service{
		{ID: "public-gateway-service", Name: "Public Gateway", URL: "https://pgw.example.com/"},
		{ID: "domain-resolver-frontend", Name: "domain-resolver-frontend", URL: "https://drf.example.com/"},
	}, tenants[0].Services)
	assert.Equal(t, []string{"pgw.example.com", "drf.example.com", "common.example.com"}, tenants[0].Routes)
	assert.Equal(t, []Service{
		{ID: "public-gateway-service", Name: "Probe Gateway", URL: "https://probe-pgw.example.com/"},
		{ID: "domain-resolver-frontend", Name: "domain-resolver-frontend", URL: "https://drf.example.com/"},
		{ID: "ui", Name: "ui", URL: "https://probe-ui.example.com/ui/"},
	}, tenants[1].Services)
	assert.Equal(t, []string{"probe-pgw.example.com", "probe-ui.example.com", "pgw.example.com", "drf.example.com", "common.example.com"},
		tenants[1].Routes)
}

func TestTenantDetailCarriesServicesAndRoutes(t *testing.T) {
	app := newRouteTestApp(t, routeData, `["common.example.com"]`)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/1eb04a1e-80da-413a-af2d-628960becca7")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `"id":"public-gateway-service"`)
	assert.Contains(t, body, `"url":"https://probe-pgw.example.com/"`)
	assert.Contains(t, body, `"routes":["probe-pgw.example.com","probe-ui.example.com","pgw.example.com","drf.example.com","common.example.com"]`)
}

func TestSiteManagementPathsAreGone(t *testing.T) {
	app := newRouteTestApp(t, routeData, `[]`)

	for _, path := range []string{
		"/api/v1/trusted-hosts",
		"/api/v1/annotated-routes?tenantId=1eb04a1e-80da-413a-af2d-628960becca7",
		"/api/v1/tenants/current/services",
		"/api/v1/site-management/openshift-routes",
	} {
		resp, _ := doGet(t, app, path)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, path)
	}
}

func TestForwardedProtocolUsesTheFirstValue(t *testing.T) {
	assert.Equal(t, "http", forwardedProtocol("HTTP, https"))
	assert.Equal(t, "", forwardedProtocol(""))
}

func TestMalformedRoutesFileIs500(t *testing.T) {
	app := newRouteTestApp(t, `{"routes": [`, `[]`)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	assert.Contains(t, body, `"error"`)
}
