package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tenant-manager paths and the site-management paths that the declarative flag turns on.
var (
	tenantManagerPaths = []string{
		"/api/v4/tenant-manager/manage/tenants",
		"/api/v4/tenant-manager/registration/tenants?dns=default",
	}
	siteManagementPaths = []string{
		"/api/v1/trusted-hosts",
		"/api/v1/site-management/openshift-routes",
		"/api/v4/tenant-manager/manage/tenants/current/service/name",
	}
)

func statusAt(t *testing.T, app *fiber.App, path string) int {
	t.Helper()
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
	require.NoError(t, err)
	return resp.StatusCode
}

func TestDeclarativeAPIsAreOffWhenTheFlagIsUnset(t *testing.T) {
	configloader.Init()
	defer configloader.Init()
	app := fiber.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	registerDeclarativeAPIs(app, ctx)

	for _, path := range append(tenantManagerPaths, siteManagementPaths...) {
		assert.Equal(t, http.StatusNotFound, statusAt(t, app, path), "GET %s", path)
	}
}

func TestDeclarativeAPIsAreOffWhenTheFlagIsFalse(t *testing.T) {
	t.Setenv("DECLARATIVE_TENANT_ENABLED", "false")
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()
	app := fiber.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	registerDeclarativeAPIs(app, ctx)

	for _, path := range append(tenantManagerPaths, siteManagementPaths...) {
		assert.Equal(t, http.StatusNotFound, statusAt(t, app, path), "GET %s", path)
	}
}

func TestDeclarativeAPIsAreOnWhenTheFlagIsTrue(t *testing.T) {
	t.Setenv("DECLARATIVE_TENANT_ENABLED", "true")
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()
	app := fiber.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	registerDeclarativeAPIs(app, ctx)

	// With no tenant file and no routes file the list endpoints answer 200 with empty lists. Each path is served, so none
	// of them answers 404.
	assert.Equal(t, http.StatusOK, statusAt(t, app, "/api/v4/tenant-manager/manage/tenants"))
	for _, path := range siteManagementPaths {
		assert.NotEqual(t, http.StatusNotFound, statusAt(t, app, path), "GET %s", path)
	}
}
