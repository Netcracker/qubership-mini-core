package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/site/repository"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/site/service"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	defaultTenant = "38dd47ab-487f-4521-b74f-795fc41d5de0"
	probeTenant   = "1eb04a1e-80da-413a-af2d-628960becca7"

	sampleRoutes = `{
		"routes": [
			{"id": "public-gateway-service", "name": "Public Gateway", "host": "pgw.example.com"},
			{"id": "domain-resolver-frontend", "host": "drf.example.com"},
			{"id": "public-gateway-service", "name": "Probe Gateway", "host": "probe-pgw.example.com",
			 "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"},
			{"id": "ui", "host": "probe-ui.example.com", "path": "/ui", "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"},
			{"id": "other", "host": "other.example.com", "tenant": "99999999-9999-4999-8999-999999999999"}
		]
	}`
)

// sampleTenantList is what the tests answer for: the default tenant, a probe tenant with a domain and a namespace, and a
// tenant that has no externalId.
var sampleTenantList = []tenant.Tenant{
	{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "default"},
	{ExternalID: "1eb04a1e-80da-413a-af2d-628960becca7", Name: "probe", DomainName: "api-spec-probe", Namespace: "junit-in-k8s"},
	{Name: "pending"},
}

// fakeTenants is a fixed tenant list for the tests, so they do not need a tenants file.
type fakeTenants []tenant.Tenant

func (f fakeTenants) ByExternalID(id string) (tenant.Tenant, bool) {
	for _, t := range f {
		if t.ExternalID != "" && strings.EqualFold(t.ExternalID, id) {
			return t, true
		}
	}
	return tenant.Tenant{}, false
}

func writeRoutes(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "routes.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func newTestApp(t *testing.T, routes string) *fiber.App {
	t.Helper()
	return newTestAppWithCommon(t, routes, `["ui.example.com", "pgw.example.com"]`)
}

// newTestAppWithCommon serves the routes and the tenants, with the given content of common-external-routes.json.
func newTestAppWithCommon(t *testing.T, routes, common string) *fiber.App {
	t.Helper()

	commonPath := filepath.Join(t.TempDir(), "common-external-routes.json")
	require.NoError(t, os.WriteFile(commonPath, []byte(common), 0o600))
	app := fiber.New()
	routesRepository := repository.New(writeRoutes(t, routes), commonPath)
	New(service.New(routesRepository, fakeTenants(sampleTenantList), "https")).Register(app)
	return app
}

func doGet(t *testing.T, app *fiber.App, target string, headers ...string) (*http.Response, string) {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	resp, err := app.Test(request)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	return resp, string(body)
}

func TestTrustedHosts(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/trusted-hosts")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"cloud-common": ["pgw.example.com", "drf.example.com", "ui.example.com"]}`, body)
}

func TestTrustedHostsWithoutAnyConfiguration(t *testing.T) {
	app := newTestAppWithCommon(t, `{}`, `[]`)

	_, body := doGet(t, app, basePath+"/trusted-hosts")

	assert.JSONEq(t, `{"cloud-common": []}`, body)
}

func TestTenantTrustedHosts(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/trusted-hosts/1eb04a1e-80da-413a-af2d-628960becca7")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"routes": ["probe-pgw.example.com", "probe-ui.example.com", "pgw.example.com", "drf.example.com"]}`, body)
}

func TestTenantTrustedHostsUnknownTenantIs500(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/trusted-hosts/99999999-9999-4999-8999-999999999999")

	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	assert.JSONEq(t, `{"error": "Tenant 99999999-9999-4999-8999-999999999999 is not present in database"}`, body)
}

func TestAnnotatedRoutes(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/annotated-routes?tenantId="+probeTenant)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `[
		{"id": "public-gateway-service", "name": "Probe Gateway", "url": "https://probe-pgw.example.com/"},
		{"id": "domain-resolver-frontend", "name": "domain-resolver-frontend", "url": "https://drf.example.com/"},
		{"id": "ui", "name": "ui", "url": "https://probe-ui.example.com/ui/"}
	]`, body)
}

func TestAnnotatedRoutesSchemeComesFromAsyncNotProtocol(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	_, withAsync := doGet(t, app, basePath+"/annotated-routes?tenantId="+defaultTenant+"&async=http")
	_, withProtocol := doGet(t, app, basePath+"/annotated-routes?tenantId="+defaultTenant+"&protocol=http")

	assert.Contains(t, withAsync, `"url":"http://pgw.example.com/"`)
	assert.Contains(t, withProtocol, `"url":"https://pgw.example.com/"`)
}

func TestAnnotatedRoutesErrors(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/annotated-routes")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.JSONEq(t, `{"error": "No tenantId specified"}`, body)

	resp, body = doGet(t, app, basePath+"/annotated-routes?tenantId=99999999-9999-4999-8999-999999999999")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.JSONEq(t, `{"error": "Tenant 99999999-9999-4999-8999-999999999999 is not present in database"}`, body)
}

func TestAnnotatedRoutesIgnoreMissingServesGeneralRoutes(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/annotated-routes?ignoreMissing=true&tenantId=99999999-9999-4999-8999-999999999999")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `[
		{"id": "public-gateway-service", "name": "Public Gateway", "url": "https://pgw.example.com/"},
		{"id": "domain-resolver-frontend", "name": "domain-resolver-frontend", "url": "https://drf.example.com/"}
	]`, body)
}

func TestAnnotatedRoutesWithoutRoutesIsEmptyList(t *testing.T) {
	app := newTestApp(t, `{}`)

	_, body := doGet(t, app, basePath+"/annotated-routes?tenantId="+defaultTenant)

	assert.Equal(t, `[]`, body)
}

func TestIdentityProviderRouteIsThePublicGateway(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/identity-provider-route?tenantId="+probeTenant)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `[{"id": "identity-provider", "name": "Identity Provider", "url": "https://probe-pgw.example.com/"}]`, body)
}

func TestIdentityProviderRouteWithoutPublicGatewayHasEmptyURL(t *testing.T) {
	app := newTestApp(t, `{}`)

	_, body := doGet(t, app, basePath+"/identity-provider-route?tenantId="+defaultTenant)

	assert.JSONEq(t, `[{"id": "identity-provider", "name": "Identity Provider", "url": ""}]`, body)
}

func TestIdentityProviderRouteRequiresTenant(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, _ := doGet(t, app, basePath+"/identity-provider-route")

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCurrentServices(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/tenants/current/services", "Tenant", probeTenant, "X-Forwarded-Proto", "HTTP, https")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `"id":"public-gateway-service"`)
	assert.Contains(t, body, `"id":"ui"`)
	assert.Contains(t, body, `"url":"http://probe-pgw.example.com/"`)
	assert.Contains(t, body, `"url":"http://probe-ui.example.com/ui/"`)
}

func TestCurrentServicesWithoutTenantAreGeneral(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	_, body := doGet(t, app, basePath+"/tenants/current/services")

	assert.Contains(t, body, `"url":"https://pgw.example.com/"`)
	assert.NotContains(t, body, "probe")
}

// The Control Panel header menu matches the service id against service-portal and shopping-portal to render its links, so
// the id must be part of the current-services answer.
func TestCurrentServicesCarriesThePortalServiceIDs(t *testing.T) {
	app := newTestApp(t, `{"routes": [
		{"id": "service-portal", "host": "service-portal.example.com"},
		{"id": "shopping-portal", "host": "shopping-portal.example.com"}
	]}`)

	_, body := doGet(t, app, basePath+"/tenants/current/services")

	assert.Contains(t, body, `"id":"service-portal"`)
	assert.Contains(t, body, `"id":"shopping-portal"`)
}

func TestCurrentServicesUnknownTenantIs500PlainText(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/tenants/current/services", "Tenant", "99999999-9999-4999-8999-999999999999")

	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	assert.Contains(t, resp.Header.Get(fiber.HeaderContentType), fiber.MIMETextPlain)
	assert.Equal(t, "Tenant 99999999-9999-4999-8999-999999999999 is not present in database", body)
}

func TestTenantRoutes(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/routes/"+probeTenant)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{
		"tenantId": "1eb04a1e-80da-413a-af2d-628960becca7",
		"sites": {"default": {
			"public-gateway-service": ["probe-pgw.example.com"],
			"domain-resolver-frontend": ["drf.example.com"],
			"ui": ["probe-ui.example.com"]
		}}
	}`, body)
}

func TestTenantRoutesWithoutOptionalFields(t *testing.T) {
	app := newTestApp(t, `{}`)

	_, body := doGet(t, app, basePath+"/routes/"+defaultTenant)

	assert.JSONEq(t, `{"tenantId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "sites": {"default": {}}}`, body)
}

func TestTenantRoutesUnknownTenantIs404(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/routes/99999999-9999-4999-8999-999999999999")

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.JSONEq(t, `{"error": "Tenant 99999999-9999-4999-8999-999999999999 is not present in database"}`, body)
}

func TestTenantRoutesWithoutMergingGeneralRoutes(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	_, body := doGet(t, app, basePath+"/routes/"+probeTenant+"?mergeGeneral=false")

	assert.NotContains(t, body, "drf.example.com")
	assert.Contains(t, body, "probe-ui.example.com")
}

func TestOpenshiftRoutes(t *testing.T) {
	app := newTestApp(t, `{"routes": [
		{"id": "public-gateway-service", "host": "pgw.example.com"},
		{"id": "ui", "host": "probe-ui.example.com", "path": "/ui", "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"}
	]}`)

	resp, body := doGet(t, app, basePath+"/openshift-routes")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `[
		{"metadata": {"name": "public-gateway-service",
			"annotations": {"netcracker.cloud/tenant.service.tenant.id": "GENERAL"}},
		 "spec": {"host": "pgw.example.com", "path": ""}},
		{"metadata": {"name": "ui",
			"annotations": {"netcracker.cloud/tenant.service.tenant.id": "1eb04a1e-80da-413a-af2d-628960becca7"}},
		 "spec": {"host": "probe-ui.example.com", "path": "/ui"}}
	]`, body)
}

func TestOpenshiftRoutesWithoutRoutesIsEmptyList(t *testing.T) {
	app := newTestApp(t, `{}`)

	_, body := doGet(t, app, basePath+"/openshift-routes")

	assert.Equal(t, `[]`, body)
}

func TestPublicServicesIsEmptyList(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/public-services")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, `[]`, body)
}

func TestMalformedRoutesFileIs500(t *testing.T) {
	app := newTestApp(t, `{"routes": [`)

	for _, path := range []string{"/trusted-hosts", "/openshift-routes", "/annotated-routes?tenantId=" + defaultTenant} {
		resp, body := doGet(t, app, basePath+path)

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode, path)
		assert.Contains(t, body, `"error"`, path)
	}
}

func TestRoutesFileChangeIsServedWithoutRestart(t *testing.T) {
	routesPath := writeRoutes(t, `{}`)
	app := fiber.New()
	routesRepository := repository.New(routesPath, filepath.Join(t.TempDir(), "absent.json"))
	New(service.New(routesRepository, fakeTenants(nil), "https")).Register(app)

	_, before := doGet(t, app, basePath+"/openshift-routes")
	require.NoError(t, os.WriteFile(routesPath, []byte(`{"routes": [{"id": "ui", "host": "ui.example.com"}]}`), 0o600))
	_, after := doGet(t, app, basePath+"/openshift-routes")

	assert.Equal(t, `[]`, before)
	assert.Contains(t, after, "ui.example.com")
}

// The config-server route registered after the site endpoints has the shape of /api/v1/routes. A site-management
// endpoint that is not provided must be answered with 404 here, not by that route.
func TestEndpointsNotProvidedAreNotFound(t *testing.T) {
	app := newTestApp(t, sampleRoutes)
	app.Get("/:application/:profile/:label", func(c fiber.Ctx) error { return c.SendString("config-server") })

	for _, path := range []string{
		"/validate",
		"/sync",
		"/reset-caches",
		"/annotated-routes-bulk",
		"/activate/create-os-tenant-alias-routes/perform/x",
		"/routes",
		"/routes/" + probeTenant + "/site",
		"/search",
	} {
		resp, body := doGet(t, app, basePath+path)

		assert.Equal(t, http.StatusNotFound, resp.StatusCode, path)
		assert.JSONEq(t, `{"error": "This site-management endpoint is not provided"}`, body, path)
	}
}

func TestServiceName(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/tenants/current/service/name", "Tenant", probeTenant)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, `"tenant-probe"`, body)
}

func TestServiceNameErrors(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, basePath+"/tenants/current/service/name")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.JSONEq(t, `{"error": "Tenant id is not specified"}`, body)

	resp, body = doGet(t, app, basePath+"/tenants/current/service/name", "Tenant", "99999999-9999-4999-8999-999999999999")
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	assert.JSONEq(t, `{"error": "Tenant 99999999-9999-4999-8999-999999999999 is not present in database"}`, body)
}

// The gateways send /api/v1/site-management/... to the service unchanged, so the prefixed paths are served too.
func TestGatewayPrefixIsServedUnchanged(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, "/api/v1/site-management/openshift-routes")

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, "pgw.example.com")
}

// Consumers use the tenant-manager path for the service name of the calling tenant; the route to this service keeps it.
func TestTenantManagerNameAliasIsServedAtItsOwnPath(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, "/api/v4/tenant-manager/manage/tenants/current/service/name", "Tenant", probeTenant)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, `"tenant-probe"`, body)
}

func TestNotProvidedUnderGatewayPrefixIs404(t *testing.T) {
	app := newTestApp(t, sampleRoutes)

	resp, body := doGet(t, app, "/api/v1/site-management/validate")

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.JSONEq(t, `{"error": "This site-management endpoint is not provided"}`, body)
}

// A malformed common-external-routes.json answers 500 for the endpoints that report the common hosts, as a malformed routes
// file does.
func TestMalformedCommonFileIs500(t *testing.T) {
	app := newTestAppWithCommon(t, sampleRoutes, `[`)

	resp, body := doGet(t, app, basePath+"/trusted-hosts")

	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	assert.Contains(t, body, `"error"`)
}
