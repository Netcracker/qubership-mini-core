package lib

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-core-lib-go-actuator-common/v2/health"
	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newProbeTestApp(t *testing.T) *fiber.App {
	healthService, err := health.NewHealthService()
	require.NoError(t, err)
	readinessService, err := health.NewHealthService()
	require.NoError(t, err)
	readinessService.AddCheck("ConsulCheck", func() health.Status {
		return health.Status{Name: health.StatusProblem}
	})

	app := fiber.New()
	registerProbeEndpoints(app, healthService, readinessService)
	app.Get("/:application/:profile", func(c *fiber.Ctx) error {
		return c.JSON(map[string]interface{}{"name": c.Params("application")})
	})
	return app
}

func getProbe(t *testing.T, app *fiber.App, path string) (int, map[string]interface{}) {
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(body, &payload), "GET %s returned %s", path, body)
	return resp.StatusCode, payload
}

func TestProbeEndpoints(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		wantCode   int
		wantStatus string
	}{
		{"liveness is up", "/health", http.StatusOK, "UP"},
		{"Actuator liveness path answers as liveness", "/health/liveness", http.StatusOK, "UP"},
		{"readiness reports the failed Consul check", "/readiness", http.StatusServiceUnavailable, "PROBLEM"},
		{"Actuator readiness path answers as readiness", "/health/readiness", http.StatusServiceUnavailable, "PROBLEM"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, payload := getProbe(t, newProbeTestApp(t), tc.path)
			assert.Equal(t, tc.wantCode, code, "GET %s", tc.path)
			assert.Equal(t, tc.wantStatus, payload["status"], "GET %s", tc.path)
		})
	}
}

// The config-server routes registered after the site endpoints include /:application/:profile/:label, which has the shape
// of /api/v1/trusted-hosts. The site endpoints must answer first.
func TestSiteEndpointsAreRegistered(t *testing.T) {
	configloader.Init()
	app := fiber.New()
	registerSiteEndpoints(app, tenant.NewStore(filepath.Join(t.TempDir(), "tenants.json")))
	app.Get("/:application/:profile", func(c *fiber.Ctx) error { return c.SendStatus(http.StatusTeapot) })
	app.Get("/:application/:profile/:label", func(c *fiber.Ctx) error { return c.SendStatus(http.StatusTeapot) })

	for _, path := range []string{"/api/v1/trusted-hosts", "/api/v1/openshift-routes", "/api/v1/public-services"} {
		assert.Equal(t, http.StatusOK, statusOf(t, app, path), "GET %s", path)
	}
	assert.Equal(t, http.StatusNotFound, statusOf(t, app, "/api/v1/validate"), "a site-management path that is not provided")
}

var declarativeAPIPaths = []string{
	"/api/v4/tenant-manager/manage/tenants",
	"/api/v4/tenant-manager/manage/tenants/not-a-uuid",
	"/api/v1/trusted-hosts",
	"/api/v1/openshift-routes",
}

func statusOf(t *testing.T, app *fiber.App, path string) int {
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
	require.NoError(t, err)
	return resp.StatusCode
}

func TestDeclarativeTenantAPIsAreOffByDefault(t *testing.T) {
	configloader.Init()
	app := fiber.New()

	registerDeclarativeTenantAPIs(app)

	for _, path := range declarativeAPIPaths {
		assert.Equal(t, http.StatusNotFound, statusOf(t, app, path), "GET %s", path)
	}
}

func TestDeclarativeTenantAPIsAreOffWhenFlagIsFalse(t *testing.T) {
	t.Setenv("DECLARATIVE_TENANT_ENABLED", "false")
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()
	app := fiber.New()

	registerDeclarativeTenantAPIs(app)

	for _, path := range declarativeAPIPaths {
		assert.Equal(t, http.StatusNotFound, statusOf(t, app, path), "GET %s", path)
	}
}

func TestDeclarativeTenantAPIsAreOnWhenFlagIsTrue(t *testing.T) {
	t.Setenv("DECLARATIVE_TENANT_ENABLED", "True")
	t.Setenv("TENANT_FILE", filepath.Join(t.TempDir(), "tenants.json"))
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()
	hooks := len(shutdownHooks)
	app := fiber.New()

	registerDeclarativeTenantAPIs(app)
	t.Cleanup(func() {
		for _, stop := range shutdownHooks[hooks:] {
			stop()
		}
		shutdownHooks = shutdownHooks[:hooks]
	})

	assert.Equal(t, http.StatusOK, statusOf(t, app, "/api/v4/tenant-manager/manage/tenants"))
	assert.Equal(t, http.StatusBadRequest, statusOf(t, app, "/api/v4/tenant-manager/manage/tenants/not-a-uuid"))
	assert.Equal(t, http.StatusOK, statusOf(t, app, "/api/v1/trusted-hosts"))
	assert.Equal(t, http.StatusOK, statusOf(t, app, "/api/v1/openshift-routes"))
}
