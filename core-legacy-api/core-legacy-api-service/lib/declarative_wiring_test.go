package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The existing tenant-manager paths and the removed paths that must answer 404 when declarative mode is off.
var declarativePaths = []string{
	"/api/v4/tenant-manager/manage/tenants",
	"/api/v4/tenant-manager/registration/tenants",
	"/api/v4/tenant-manager/registration/tenants?dns=default",
	"/api/v1/trusted-hosts",
	"/api/v1/site-management/openshift-routes",
}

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

	for _, path := range declarativePaths {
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

	for _, path := range declarativePaths {
		assert.Equal(t, http.StatusNotFound, statusAt(t, app, path), "GET %s", path)
	}
}

func TestDeclarativeAPIsAreOnWhenTheFlagIsTrue(t *testing.T) {
	t.Setenv("DECLARATIVE_TENANT_ENABLED", "true")
	t.Setenv("DECLARATIVE_TENANT_FILE", filepath.Join(t.TempDir(), "tenants.json"))
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()
	app := fiber.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	registerDeclarativeAPIs(app, ctx)

	// With no tenant file the list answers 200 with an empty list; lookups answer their own empty-store responses. The
	// site-management paths are gone and answer 404.
	assert.Equal(t, http.StatusOK, statusAt(t, app, "/api/v4/tenant-manager/manage/tenants"))
	assert.Equal(t, http.StatusNotFound, statusAt(t, app, "/api/v4/tenant-manager/registration/tenants"))
	assert.Equal(t, http.StatusNotFound, statusAt(t, app, "/api/v4/tenant-manager/registration/tenants?dns=default"))
	assert.Equal(t, http.StatusNotFound, statusAt(t, app, "/api/v1/trusted-hosts"))
	assert.Equal(t, http.StatusNotFound, statusAt(t, app, "/api/v1/site-management/openshift-routes"))
}
