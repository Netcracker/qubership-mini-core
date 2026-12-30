package repository

import (
	"os"
	"path/filepath"
	"testing"

	routemodel "github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sampleRoutes = `{
	"tenants": [],
	"routes": [
		{"id": "public-gateway-service", "name": "Public Gateway", "host": "pgw.example.com"},
		{"id": "domain-resolver-frontend", "host": "drf.example.com"},
		{"id": "public-gateway-service", "name": "Probe Gateway", "host": "probe-pgw.example.com",
		 "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"},
		{"id": "ui", "host": "probe-ui.example.com", "path": "/ui", "tenant": "1eb04a1e-80da-413a-af2d-628960becca7"},
		{"id": "other", "host": "other.example.com", "tenant": "99999999-9999-4999-8999-999999999999"}
	]
}`

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoadRejectsDeprecatedDomainName(t *testing.T) {
	for name, content := range map[string]string{
		"object file": `{"tenants": [{"tenantId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default", "domainName": "acme.example.com", "routes": []}]}`,
		"bare array":  `[{"tenantId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default", "domainName": "", "routes": []}]`,
	} {
		t.Run(name, func(t *testing.T) {
			path := writeFile(t, "tenants.json", content)

			_, err := load(path)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "domainName is deprecated")
		})
	}
}

func TestLoadAbsentFileIsEmpty(t *testing.T) {
	routes, err := load(filepath.Join(t.TempDir(), "missing.json"))

	require.NoError(t, err)
	assert.Empty(t, routes.Routes)
}

func TestLoadReadsRoutesBesideTenants(t *testing.T) {
	routes, err := load(writeFile(t, "tenants.json", `{
		"tenants": [{"tenantId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"}],
		"routes": [{"id": "public-gateway-service", "host": "pgw.example.com"}]
	}`))

	require.NoError(t, err)
	require.Len(t, routes.Routes, 1)
	assert.Equal(t, "public-gateway-service", routes.Routes[0].ID)
}

func TestLoadTheOlderTenantsArrayHasNoRoutes(t *testing.T) {
	routes, err := load(writeFile(t, "tenants.json", `[{"tenantId": "38dd47ab-487f-4521-b74f-795fc41d5de0"}]`))

	require.NoError(t, err)
	assert.Empty(t, routes.Routes)
}

func TestLoadReadsRoutesInsideEachTenant(t *testing.T) {
	routes, err := load(writeFile(t, "tenants.json", `{
		"tenants": [
			{
				"tenantId": "38dd47ab-487f-4521-b74f-795fc41d5de0",
				"name": "default",
				"routes": [
					{"id": "portal", "host": "portal-default.example.com"},
					{"id": "shared", "host": "shared-default.example.com", "tenant": "ignored"}
				]
			},
			{
				"tenantId": "1eb04a1e-80da-413a-af2d-628960becca7",
				"name": "probe",
				"routes": [{"id": "portal", "host": "portal-probe.example.com"}]
			}
		],
		"routes": [{"id": "common", "host": "common.example.com"}]
	}`))

	require.NoError(t, err)
	require.Len(t, routes.Routes, 4)
	assert.Equal(t, routemodel.Route{ID: "common", Name: "common", Host: "common.example.com"}, routes.Routes[0])
	assert.Equal(t, routemodel.Route{ID: "portal", Name: "portal", Host: "portal-default.example.com",
		Tenant: "38dd47ab-487f-4521-b74f-795fc41d5de0"}, routes.Routes[1])
	assert.Equal(t, routemodel.Route{ID: "shared", Name: "shared", Host: "shared-default.example.com",
		Tenant: "38dd47ab-487f-4521-b74f-795fc41d5de0"}, routes.Routes[2])
	assert.Equal(t, routemodel.Route{ID: "portal", Name: "portal", Host: "portal-probe.example.com",
		Tenant: "1eb04a1e-80da-413a-af2d-628960becca7"}, routes.Routes[3])
}

func TestLoadReadsNestedRoutesFromTheOlderTenantsArray(t *testing.T) {
	routes, err := load(writeFile(t, "tenants.json", `[{
		"tenantId": "38dd47ab-487f-4521-b74f-795fc41d5de0",
		"routes": [{"id": "portal", "host": "portal.example.com"}]
	}]`))

	require.NoError(t, err)
	require.Len(t, routes.Routes, 1)
	assert.Equal(t, "38dd47ab-487f-4521-b74f-795fc41d5de0", routes.Routes[0].Tenant)
}

func TestLoadSkipsRoutesOfTenantWithoutTenantID(t *testing.T) {
	routes, err := load(writeFile(t, "tenants.json", `{
		"tenants": [{"name": "no-id", "routes": [{"id": "portal", "host": "portal.example.com"}]}]
	}`))

	require.NoError(t, err)
	assert.Empty(t, routes.Routes)
}

func TestLoadMalformedFileFails(t *testing.T) {
	_, err := load(writeFile(t, "tenants.json", `{"routes": [`))

	assert.Error(t, err)
}

func TestLoadRejectsObjectWithoutTenantsKey(t *testing.T) {
	_, err := load(writeFile(t, "tenants.json", `{"routes": []}`))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "tenants key is required")
}

func TestLoadDropsRoutesThatCannotBeServed(t *testing.T) {
	routes, err := load(writeFile(t, "tenants.json", `{"tenants": [], "routes": [
		{"id": "kept", "host": "kept.example.com"},
		{"id": "no-host"},
		{"host": "no-id.example.com"}
	]}`))

	require.NoError(t, err)
	require.Len(t, routes.Routes, 1)
	assert.Equal(t, "kept", routes.Routes[0].ID)
}

func TestLoadNameDefaultsToID(t *testing.T) {
	routes, err := load(writeFile(t, "tenants.json", sampleRoutes))

	require.NoError(t, err)
	assert.Equal(t, "domain-resolver-frontend", routes.Routes[1].Name)
	assert.Equal(t, "Public Gateway", routes.Routes[0].Name)
}

func TestRepositoryLoadCombinesRoutesAndCommonHosts(t *testing.T) {
	routes, err := New(
		writeFile(t, "tenants.json", sampleRoutes),
		writeFile(t, "common-external-routes.json", `["ui.example.com"]`),
	).Load()

	require.NoError(t, err)
	assert.Equal(t, "pgw.example.com", routes.Routes[0].Host)
	assert.Equal(t, []string{"ui.example.com"}, routes.Common)
}

func TestLoadCommonReadsTheHostList(t *testing.T) {
	common, err := loadCommon(writeFile(t, "common-external-routes.json",
		`["ui.example.com", "", "login.example.com"]`))

	require.NoError(t, err)
	assert.Equal(t, []string{"ui.example.com", "login.example.com"}, common)
}

func TestLoadCommonAbsentFileIsEmpty(t *testing.T) {
	common, err := loadCommon(filepath.Join(t.TempDir(), "absent.json"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, common)
}

func TestLoadCommonMalformedFileFails(t *testing.T) {
	_, err := loadCommon(writeFile(t, "common-external-routes.json", `{"not": "a list"}`))

	assert.Error(t, err)
}
