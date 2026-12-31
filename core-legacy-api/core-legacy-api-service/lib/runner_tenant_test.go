package lib

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newGuardedTenantApp mounts handlers under /api/v4/tenant-manager behind tenantGuard, the way RunService mounts the
// tenant-manager group, with the config-server catch-all after it as in RunService.
func newGuardedTenantApp(tenantStartErr error) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: config.FiberErrorHandler})
	ok := func(c *fiber.Ctx) error { return c.Status(http.StatusOK).SendString("ok") }

	api := app.Group("/api/v4/tenant-manager", tenantGuard(tenantStartErr))
	api.Get("/manage/tenants", ok)
	api.Get("/manage/tenants/:objectId", ok)
	api.Get("/registration/tenants", ok)
	api.Get("/registration/tenants/:id/name", ok)
	api.Post("/tenants/default/sync", ok)
	api.Get("/watch/info", ok)
	api.Get("/watch", ok)
	api.Get("/watch/*", ok)

	app.Get("/:application/:profile", ok)
	return app
}

func TestTenantGuardAnswers500WhenStoreFailedToStart(t *testing.T) {
	app := newGuardedTenantApp(errors.New("cannot read the tenants file: permission denied"))

	paths := []string{
		"/api/v4/tenant-manager/manage/tenants",
		"/api/v4/tenant-manager/manage/tenants/6a0d7f0e-1f1b-4f1e-9d0f-2b3c4d5e6f70",
		"/api/v4/tenant-manager/registration/tenants",
		"/api/v4/tenant-manager/registration/tenants/6a0d7f0e-1f1b-4f1e-9d0f-2b3c4d5e6f70/name",
		"/api/v4/tenant-manager/watch/info",
		"/api/v4/tenant-manager/watch",
		"/api/v4/tenant-manager/watch/123/abc/websocket",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
			require.NoError(t, err)
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.Equal(t, http.StatusInternalServerError, resp.StatusCode, string(body))

			var payload config.ErrorResponse
			require.NoError(t, json.Unmarshal(body, &payload), string(body))
			assert.Equal(t, http.StatusInternalServerError, payload.Status)
			assert.Equal(t, "Internal Server Error", payload.Error)
			assert.Equal(t, path, payload.Path)
		})
	}
}

func TestTenantGuardAnswers500OnSyncWhenStoreFailedToStart(t *testing.T) {
	app := newGuardedTenantApp(errors.New("boom"))
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/v4/tenant-manager/tenants/default/sync", nil))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode, string(body))

	var payload config.ErrorResponse
	require.NoError(t, json.Unmarshal(body, &payload), string(body))
	assert.Equal(t, http.StatusInternalServerError, payload.Status)
}

func TestTenantGuardLeavesOtherPathsAlone(t *testing.T) {
	app := newGuardedTenantApp(errors.New("boom"))
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/config-server/default", nil))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestTenantGuardPassesThroughWhenStoreStarted(t *testing.T) {
	app := newGuardedTenantApp(nil)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v4/tenant-manager/manage/tenants", nil))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
