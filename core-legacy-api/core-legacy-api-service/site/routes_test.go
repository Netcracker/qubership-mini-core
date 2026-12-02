package site

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	probeTenant = "1eb04a1e-80da-413a-af2d-628960becca7"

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

func writeRoutes(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "routes.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func ids(routes []Route) []string {
	result := []string{}
	for _, route := range routes {
		result = append(result, route.ID)
	}
	return result
}

func TestLoadAbsentFileIsEmpty(t *testing.T) {
	routes, err := Load(filepath.Join(t.TempDir(), "missing.json"))

	require.NoError(t, err)
	assert.Empty(t, routes.Routes)
}

func TestLoadMalformedFileFails(t *testing.T) {
	_, err := Load(writeRoutes(t, `{"routes": [`))

	assert.Error(t, err)
}

func TestLoadDropsRoutesThatCannotBeServed(t *testing.T) {
	routes, err := Load(writeRoutes(t, `{"routes": [
		{"id": "kept", "host": "kept.example.com"},
		{"id": "no-host"},
		{"host": "no-id.example.com"}
	]}`))

	require.NoError(t, err)
	assert.Equal(t, []string{"kept"}, ids(routes.Routes))
}

func TestLoadNameDefaultsToID(t *testing.T) {
	routes, err := Load(writeRoutes(t, sampleRoutes))

	require.NoError(t, err)
	assert.Equal(t, "domain-resolver-frontend", routes.Routes[1].Name)
	assert.Equal(t, "Public Gateway", routes.Routes[0].Name)
}

func TestForTenantRouteWinsOverGeneralOne(t *testing.T) {
	routes, err := Load(writeRoutes(t, sampleRoutes))
	require.NoError(t, err)

	visible := routes.For(probeTenant)

	assert.Equal(t, []string{"public-gateway-service", "domain-resolver-frontend", "ui"}, ids(visible))
	assert.Equal(t, "probe-pgw.example.com", visible[0].Host)
}

func TestForMatchesTenantIgnoringCase(t *testing.T) {
	routes, err := Load(writeRoutes(t, sampleRoutes))
	require.NoError(t, err)

	assert.Equal(t, ids(routes.For(probeTenant)), ids(routes.For("1EB04A1E-80DA-413A-AF2D-628960BECCA7")))
}

func TestForWithoutTenantIsGeneralOnly(t *testing.T) {
	routes, err := Load(writeRoutes(t, sampleRoutes))
	require.NoError(t, err)

	visible := routes.For("")

	assert.Equal(t, []string{"public-gateway-service", "domain-resolver-frontend"}, ids(visible))
	assert.Equal(t, "pgw.example.com", visible[0].Host)
}

func TestHosts(t *testing.T) {
	routes, err := Load(writeRoutes(t, sampleRoutes))
	require.NoError(t, err)

	assert.Equal(t, []string{"probe-pgw.example.com", "probe-ui.example.com"}, routes.TenantHosts(probeTenant))
	assert.Equal(t, []string{}, routes.TenantHosts("00000000-0000-4000-8000-000000000000"))
	assert.Equal(t, []string{"pgw.example.com", "drf.example.com"}, routes.GeneralHosts())
	routes.Common = []string{"ui.example.com", "pgw.example.com"}
	assert.Equal(t, []string{"pgw.example.com", "drf.example.com", "ui.example.com"}, routes.CloudCommon())
}

func TestURL(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{path: "", expected: "https://host.example.com/"},
		{path: "/", expected: "https://host.example.com/"},
		{path: "/ui", expected: "https://host.example.com/ui/"},
		{path: "ui/app", expected: "https://host.example.com/ui/app/"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			route := Route{Host: "host.example.com", Path: test.path}

			assert.Equal(t, test.expected, route.URL("https"))
		})
	}
}

func TestConfigDefaults(t *testing.T) {
	configloader.Init()
	defer configloader.Init()

	assert.Equal(t, DefaultFilePath, FilePath())
	assert.Equal(t, DefaultProtocol, Protocol())
}

func TestConfigFromEnvironment(t *testing.T) {
	t.Setenv("SITE_ROUTES_FILE", "/tmp/routes.json")
	t.Setenv("CLOUD_PROTOCOL", "http")
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()

	assert.Equal(t, "/tmp/routes.json", FilePath())
	assert.Equal(t, "http", Protocol())
}

// The chart renders CLOUD_PROTOCOL from a value that has no default, so the variable can be set and empty.
func TestConfigEmptyEnvironmentFallsBack(t *testing.T) {
	t.Setenv("SITE_ROUTES_FILE", "")
	t.Setenv("CLOUD_PROTOCOL", "")
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()

	assert.Equal(t, DefaultFilePath, FilePath())
	assert.Equal(t, DefaultProtocol, Protocol())
}

func TestOwnLeavesOutGeneralRoutes(t *testing.T) {
	routes, err := Load(writeRoutes(t, sampleRoutes))
	require.NoError(t, err)

	assert.Equal(t, []string{"public-gateway-service", "ui"}, ids(routes.Own(probeTenant)))
	assert.Equal(t, []string{}, ids(routes.Own("")), "a request without a tenant owns nothing")
}

func TestHostOf(t *testing.T) {
	tests := map[string]string{
		"a.example.com":             "a.example.com",
		"https://a.example.com/x/y": "a.example.com",
		"http://a.example.com:8080": "a.example.com:8080",
		"A.Example.com":             "A.Example.com",
		"%zz":                       "",
	}
	for address, host := range tests {
		assert.Equal(t, host, HostOf(address), address)
	}
}

func TestLoadCommonReadsTheHostList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "common-external-routes.json")
	require.NoError(t, os.WriteFile(path, []byte(`["ui.example.com", "", "login.example.com"]`), 0o600))

	common, err := LoadCommon(path)

	require.NoError(t, err)
	assert.Equal(t, []string{"ui.example.com", "login.example.com"}, common)
}

func TestLoadCommonAbsentFileIsEmpty(t *testing.T) {
	common, err := LoadCommon(filepath.Join(t.TempDir(), "absent.json"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, common)
}

func TestLoadCommonMalformedFileFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "common-external-routes.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"not": "a list"}`), 0o600))

	_, err := LoadCommon(path)

	assert.Error(t, err)
}
