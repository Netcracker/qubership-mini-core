package tenant

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const defaultTenantID = "38dd47ab-487f-4521-b74f-795fc41d5de0"

// mountTenantRoutes mirrors what lib/runner.go registers: the routes live in the runner, so the tests mount them the
// same way instead of calling a registration method the package does not have.
func mountTenantRoutes(app *fiber.App, store *Store) {
	controller := NewController(store)

	api := app.Group("/api/v4/tenant-manager")
	api.Get("/manage/tenants", controller.GetTenants)
	api.Get("/manage/tenants/:objectId", controller.GetTenantByExternalID)
	api.Get("/registration/tenants", controller.FindTenantIDByDNS)
	api.Get("/registration/tenants/:id/name", controller.GetTenantNameByExternalID)
	api.Get("/watch", controller.Watch)
	api.Get("/watch/*", controller.Watch)
}

func newTestApp(t *testing.T, content string) *fiber.App {
	t.Helper()

	path := filepath.Join(t.TempDir(), "tenants.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	store := newStore(path)
	require.NoError(t, store.reload())

	app := fiber.New()
	mountTenantRoutes(app, store)
	return app
}

func doGet(t *testing.T, app *fiber.App, target string) (*http.Response, string) {
	t.Helper()

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, target, nil))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	return resp, string(body)
}

func TestGetTenants(t *testing.T) {
	app := newTestApp(t, twoTenants)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get(fiber.HeaderContentType), fiber.MIMEApplicationJSON)
	assert.JSONEq(t, `[
		{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default",
		 "domainName": "", "namespace": "", "status": "ACTIVE"},
		{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
		 "domainName": "api-spec-probe", "namespace": "junit-in-k8s", "status": "ACTIVE"}
	]`, body)
}

func TestGetTenantsEmptySnapshot(t *testing.T) {
	app := newTestApp(t, `[]`)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, `[]`, body)
}

func TestGetTenantsIgnoresSearch(t *testing.T) {
	app := newTestApp(t, twoTenants)

	_, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants?search=status=ACTIVE&routes=true")

	var tenants []Tenant
	require.NoError(t, json.Unmarshal([]byte(body), &tenants))
	assert.Len(t, tenants, 2)
}

func TestGetTenantByExternalID(t *testing.T) {
	app := newTestApp(t, twoTenants)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/"+defaultTenantID)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default",
		"domainName": "", "namespace": "", "status": "ACTIVE"}`, body)
}

func TestGetTenantByUpperCaseExternalID(t *testing.T) {
	app := newTestApp(t, twoTenants)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/"+strings.ToUpper(defaultTenantID))

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `"name":"default"`)
}

func TestGetTenantByInvalidObjectID(t *testing.T) {
	app := newTestApp(t, twoTenants)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/foobar")

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, resp.Header.Get(fiber.HeaderContentType), fiber.MIMEApplicationJSON)
	assert.Equal(t, `{"errorMessage": "ObjectId = foobar is not valid"}`, body)
}

func TestGetTenantByUnknownObjectID(t *testing.T) {
	app := newTestApp(t, twoTenants)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/11111111-1111-1111-1111-111111111111")

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "Tenant with objectId = 11111111-1111-1111-1111-111111111111 was not found", body)
}

func TestFindTenantIDByName(t *testing.T) {
	app := newTestApp(t, twoTenants)

	tests := []struct {
		name     string
		target   string
		expected string
	}{
		{name: "by name", target: "/api/v4/tenant-manager/registration/tenants?dns=default", expected: defaultTenantID},
		{name: "by name ignoring case", target: "/api/v4/tenant-manager/registration/tenants?dns=DEFAULT", expected: defaultTenantID},
		{name: "by domainName", target: "/api/v4/tenant-manager/registration/tenants?dns=api-spec-probe", expected: "1eb04a1e-80da-413a-af2d-628960becca7"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resp, body := doGet(t, app, test.target)

			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Contains(t, resp.Header.Get(fiber.HeaderContentType), "text/plain")
			assert.Equal(t, test.expected, body)
		})
	}
}

func TestFindTenantIDNotFound(t *testing.T) {
	app := newTestApp(t, twoTenants)

	tests := []struct {
		name   string
		target string
	}{
		{name: "unknown name", target: "/api/v4/tenant-manager/registration/tenants?dns=unknown"},
		{name: "namespace is not matched", target: "/api/v4/tenant-manager/registration/tenants?dns=junit-in-k8s"},
		{name: "empty parameter", target: "/api/v4/tenant-manager/registration/tenants?dns="},
		{name: "missing parameter", target: "/api/v4/tenant-manager/registration/tenants"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resp, body := doGet(t, app, test.target)

			assert.Equal(t, http.StatusNotFound, resp.StatusCode)
			assert.Empty(t, body)
		})
	}
}

func TestFindTenantIDWithoutExternalID(t *testing.T) {
	app := newTestApp(t, `[{"name": "default"}]`)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/registration/tenants?dns=default")

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Empty(t, body)
}

func TestGetTenantWithoutExternalID(t *testing.T) {
	app := newTestApp(t, `[{"name": "default"}]`)

	_, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.Contains(t, body, `"externalId":""`)
}

func TestGetTenantNameByExternalID(t *testing.T) {
	app := newTestApp(t, twoTenants)

	tests := []struct {
		name     string
		target   string
		expected string
	}{
		{name: "by id", target: "/api/v4/tenant-manager/registration/tenants/" + defaultTenantID + "/name", expected: "default"},
		{name: "by upper-case id", target: "/api/v4/tenant-manager/registration/tenants/" + strings.ToUpper(defaultTenantID) + "/name", expected: "default"},
		{name: "by id of another tenant", target: "/api/v4/tenant-manager/registration/tenants/1eb04a1e-80da-413a-af2d-628960becca7/name", expected: "probe"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resp, body := doGet(t, app, test.target)

			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, tenantNameContentType, resp.Header.Get(fiber.HeaderContentType))
			assert.Equal(t, test.expected, body)
		})
	}
}

func TestGetTenantNameNotFound(t *testing.T) {
	tests := []struct {
		name    string
		tenants string
		target  string
	}{
		{
			name:    "unknown id",
			tenants: twoTenants,
			target:  "/api/v4/tenant-manager/registration/tenants/11111111-1111-1111-1111-111111111111/name",
		},
		{
			name:    "malformed id",
			tenants: twoTenants,
			target:  "/api/v4/tenant-manager/registration/tenants/foobar/name",
		},
		{
			name:    "tenant without externalId",
			tenants: `[{"name": "default"}]`,
			target:  "/api/v4/tenant-manager/registration/tenants/" + defaultTenantID + "/name",
		},
		{
			name:    "empty snapshot",
			tenants: `[]`,
			target:  "/api/v4/tenant-manager/registration/tenants/" + defaultTenantID + "/name",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := newTestApp(t, test.tenants)
			resp, body := doGet(t, app, test.target)

			assert.Equal(t, http.StatusNotFound, resp.StatusCode)
			assert.Equal(t, tenantNameContentType, resp.Header.Get(fiber.HeaderContentType))
			assert.Equal(t, tenantNameNotFound, body)
		})
	}
}
