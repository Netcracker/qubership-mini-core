package lib

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-core-lib-go-actuator-common/v2/health"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/controller"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/store"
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

// TestRegisterTenantEndpoints proves the runner wires every tenant-manager path; with an empty store each handler answers
// its own "nothing there" response rather than a router 404, which is what a missing route would produce.
func TestRegisterTenantEndpoints(t *testing.T) {
	app := fiber.New()
	watchHandler := func(c *fiber.Ctx) error {
		return c.SendStatus(http.StatusBadRequest)
	}
	registerTenantEndpoints(app, controller.New(store.New()), watchHandler)

	cases := []struct {
		name     string
		path     string
		wantCode int
	}{
		{"list", "/api/v4/tenant-manager/manage/tenants", http.StatusOK},
		{"by id", "/api/v4/tenant-manager/manage/tenants/38dd47ab-487f-4521-b74f-795fc41d5de0", http.StatusNotFound},
		{"dns", "/api/v4/tenant-manager/registration/tenants?dns=default", http.StatusNotFound},
		{"name", "/api/v4/tenant-manager/registration/tenants/38dd47ab-487f-4521-b74f-795fc41d5de0/name", http.StatusNotFound},
		{"watch", "/api/v4/tenant-manager/watch", http.StatusBadRequest},
		{"watch with the client suffix", "/api/v4/tenant-manager/watch/000/abcdefghijklmnop/websocket", http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			assert.Equal(t, tc.wantCode, resp.StatusCode, "GET %s", tc.path)
		})
	}
}
