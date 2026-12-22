package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
	routeservice "github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type emptyRouteRepository struct{}

func (emptyRouteRepository) Load() (routes.Routes, error) {
	return routes.Routes{}, nil
}

const defaultTenantID = "38dd47ab-487f-4521-b74f-795fc41d5de0"

const twoTenantsJSON = `[
	{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
	{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe", "namespace": "junit-in-k8s"}
]`

// tenantsOf is the fixture loader: the file shape, with the status the source adds.
func tenantsOf(t *testing.T, content string) []*model.Tenant {
	t.Helper()

	var tenants []*model.Tenant
	require.NoError(t, json.Unmarshal([]byte(content), &tenants))
	for _, tenant := range tenants {
		tenant.Status = model.StatusActive
	}
	return tenants
}

// fakeStore is the tenant list the handlers read, without the real store: the controller depends on the interface.
type fakeStore []*model.Tenant

func (f fakeStore) List() []*model.Tenant {
	if len(f) == 0 {
		return []*model.Tenant{}
	}
	return f
}

func (f fakeStore) ByExternalID(id string) (*model.Tenant, bool) {
	var found *model.Tenant
	var matched bool
	for _, tenant := range f {
		if strings.EqualFold(tenant.ExternalID, id) {
			found, matched = tenant, true
		}
	}
	return found, matched
}

func (f fakeStore) ByDNS(value string) (*model.Tenant, bool) {
	var found *model.Tenant
	var matched bool
	for _, tenant := range f {
		if strings.EqualFold(tenant.Name, value) {
			found, matched = tenant, true
		}
	}
	return found, matched
}

func newTestApp(t *testing.T, tenants []*model.Tenant) *fiber.App {
	t.Helper()

	controller := New(fakeStore(tenants), routeservice.New(emptyRouteRepository{}, "https"))

	app := fiber.New()
	api := app.Group("/api/v4/tenant-manager")
	api.Get("/manage/tenants", controller.GetTenants)
	api.Get("/manage/tenants/:objectId", controller.GetTenantByExternalID)
	api.Get("/registration/tenants", controller.FindTenantIDByDNS)
	api.Get("/registration/tenants/:id/domainName", controller.DeprecatedDomainName)
	api.Get("/registration/tenants/:id/name", controller.GetTenantNameByExternalID)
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
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotEmpty(t, resp.Header.Get(fiber.HeaderContentType))
	assert.Contains(t, body, `"externalId":"`+defaultTenantID+`"`)
	assert.Contains(t, body, `"status":"ACTIVE"`)
	assert.NotContains(t, body, "domainName")

	var received []map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(body), &received))
	require.Len(t, received, 2)
	assert.Len(t, received[0], 6, "every tenant carries the four tenant fields and the route data")
}

func TestGetTenantsIgnoresSearch(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	_, filtered := doGet(t, app, "/api/v4/tenant-manager/manage/tenants?search=status=ACTIVE")
	_, unfiltered := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.JSONEq(t, unfiltered, filtered, "search is accepted and does not filter")
}

func TestGetTenantsEmptySnapshot(t *testing.T) {
	app := newTestApp(t, nil)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "[]", body)
}

func TestGetTenantByExternalID(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/"+defaultTenantID)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `"name":"default"`)
	assert.Contains(t, body, `"status":"ACTIVE"`)
	assert.NotContains(t, body, "objectId")
	assert.NotContains(t, body, "domainName")
	assert.NotContains(t, body, `"admin"`)
}

func TestGetTenantByUpperCaseExternalID(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/"+strings.ToUpper(defaultTenantID))

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `"name":"default"`)
}

func TestGetTenantByInvalidObjectID(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/foobar")

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.NotEmpty(t, resp.Header.Get(fiber.HeaderContentType))
	assert.Equal(t, `{"errorMessage":"ObjectId = foobar is not valid"}`, body)
}

func TestGetTenantByUnknownObjectID(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/11111111-1111-1111-1111-111111111111")

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Contains(t, resp.Header.Get(fiber.HeaderContentType), fiber.MIMETextPlainCharsetUTF8)
	assert.Equal(t, "Tenant with objectId = 11111111-1111-1111-1111-111111111111 was not found", body)
}

func TestGetTenantWithoutExternalID(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, `[{"name": "default"}]`))

	_, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants")

	assert.Contains(t, body, `"externalId":""`)
}

func TestFindTenantIDByName(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	tests := []struct {
		name     string
		target   string
		expected string
	}{
		{name: "by name", target: "/api/v4/tenant-manager/registration/tenants?dns=default", expected: defaultTenantID},
		{name: "by name ignoring case", target: "/api/v4/tenant-manager/registration/tenants?dns=DEFAULT", expected: defaultTenantID},
		{name: "by probe name", target: "/api/v4/tenant-manager/registration/tenants?dns=probe", expected: "1eb04a1e-80da-413a-af2d-628960becca7"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resp, body := doGet(t, app, test.target)

			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Contains(t, resp.Header.Get(fiber.HeaderContentType), fiber.MIMETextPlainCharsetUTF8)
			assert.Equal(t, test.expected, body)
		})
	}
}

func TestFindTenantIDNotFound(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	tests := []struct {
		name   string
		target string
	}{
		{name: "unknown name", target: "/api/v4/tenant-manager/registration/tenants?dns=unknown"},
		{name: "deprecated domain name is not matched", target: "/api/v4/tenant-manager/registration/tenants?dns=api-spec-probe"},
		{name: "no dns", target: "/api/v4/tenant-manager/registration/tenants"},
		{name: "empty dns", target: "/api/v4/tenant-manager/registration/tenants?dns="},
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
	app := newTestApp(t, tenantsOf(t, `[{"name": "default"}]`))

	resp, body := doGet(t, app, "/api/v4/tenant-manager/registration/tenants?dns=default")

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Empty(t, body)
}

func TestDeprecatedDomainName(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	for _, target := range []string{
		"/api/v4/tenant-manager/registration/tenants/" + defaultTenantID + "/domainName",
		"/api/v4/tenant-manager/registration/tenants/1eb04a1e-80da-413a-af2d-628960becca7/domainName",
	} {
		t.Run(target, func(t *testing.T) {
			resp, body := doGet(t, app, target)

			assert.Equal(t, http.StatusGone, resp.StatusCode)
			assert.Contains(t, body, "domainName is deprecated")
		})
	}
}

func TestGetTenantNameByExternalID(t *testing.T) {
	app := newTestApp(t, tenantsOf(t, twoTenantsJSON))

	tests := []struct {
		name     string
		target   string
		expected string
	}{
		{name: "by id", target: "/api/v4/tenant-manager/registration/tenants/" + defaultTenantID + "/name", expected: "default"},
		{
			name:     "by upper-case id",
			target:   "/api/v4/tenant-manager/registration/tenants/" + strings.ToUpper(defaultTenantID) + "/name",
			expected: "default",
		},
		{
			name:     "by id of another tenant",
			target:   "/api/v4/tenant-manager/registration/tenants/1eb04a1e-80da-413a-af2d-628960becca7/name",
			expected: "probe",
		},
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
		tenants []*model.Tenant
		target  string
	}{
		{
			name:    "unknown id",
			tenants: tenantsOf(t, twoTenantsJSON),
			target:  "/api/v4/tenant-manager/registration/tenants/11111111-1111-1111-1111-111111111111/name",
		},
		{
			name:    "malformed id",
			tenants: tenantsOf(t, twoTenantsJSON),
			target:  "/api/v4/tenant-manager/registration/tenants/foobar/name",
		},
		{
			name:    "tenant without externalId",
			tenants: tenantsOf(t, `[{"name": "default"}]`),
			target:  "/api/v4/tenant-manager/registration/tenants/" + defaultTenantID + "/name",
		},
		{
			name:    "empty snapshot",
			tenants: nil,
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
