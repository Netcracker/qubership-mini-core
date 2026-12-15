package routes

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const probeTenant = "1eb04a1e-80da-413a-af2d-628960becca7"

func sampleRoutes() Routes {
	return Routes{Routes: []Route{
		{ID: "public-gateway-service", Name: "Public Gateway", Host: "pgw.example.com"},
		{ID: "domain-resolver-frontend", Name: "domain-resolver-frontend", Host: "drf.example.com"},
		{ID: "public-gateway-service", Name: "Probe Gateway", Host: "probe-pgw.example.com", Tenant: probeTenant},
		{ID: "ui", Name: "ui", Host: "probe-ui.example.com", Path: "/ui", Tenant: probeTenant},
		{ID: "other", Name: "other", Host: "other.example.com", Tenant: "99999999-9999-4999-8999-999999999999"},
	}}
}

func ids(routes []Route) []string {
	result := []string{}
	for _, route := range routes {
		result = append(result, route.ID)
	}
	return result
}

func TestForTenantRouteWinsOverGeneralOne(t *testing.T) {
	visible := sampleRoutes().For(probeTenant)

	assert.Equal(t, []string{"public-gateway-service", "domain-resolver-frontend", "ui"}, ids(visible))
	assert.Equal(t, "probe-pgw.example.com", visible[0].Host)
}

func TestForMatchesTenantIgnoringCase(t *testing.T) {
	routes := sampleRoutes()

	assert.Equal(t, ids(routes.For(probeTenant)), ids(routes.For("1EB04A1E-80DA-413A-AF2D-628960BECCA7")))
}

func TestForWithoutTenantIsGeneralOnly(t *testing.T) {
	visible := sampleRoutes().For("")

	assert.Equal(t, []string{"public-gateway-service", "domain-resolver-frontend"}, ids(visible))
	assert.Equal(t, "pgw.example.com", visible[0].Host)
}

func TestOwnLeavesOutGeneralRoutes(t *testing.T) {
	routes := sampleRoutes()

	assert.Equal(t, []string{"public-gateway-service", "ui"}, ids(routes.Own(probeTenant)))
	assert.Equal(t, []string{}, ids(routes.Own("")), "a request without a tenant owns nothing")
}

func TestHosts(t *testing.T) {
	routes := sampleRoutes()

	assert.Equal(t, []string{"probe-pgw.example.com", "probe-ui.example.com"}, routes.TenantHosts(probeTenant))
	assert.Equal(t, []string{}, routes.TenantHosts("00000000-0000-4000-8000-000000000000"))
	assert.Equal(t, []string{"pgw.example.com", "drf.example.com"}, routes.GeneralHosts())
	assert.Equal(t, []string{"probe-pgw.example.com", "probe-ui.example.com", "pgw.example.com", "drf.example.com"},
		routes.TrustedHosts(probeTenant))
	assert.Equal(t, []string{"pgw.example.com", "drf.example.com"}, routes.TrustedHosts(""))

	routes.Common = []string{"ui.example.com", "pgw.example.com"}
	assert.Equal(t, []string{"pgw.example.com", "drf.example.com", "ui.example.com"}, routes.CloudCommon())
	assert.Equal(t, []string{"probe-pgw.example.com", "probe-ui.example.com", "pgw.example.com", "drf.example.com", "ui.example.com"},
		routes.TrustedHostsWithCommon(probeTenant))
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

func TestHostsByServiceGroupsAndDeduplicates(t *testing.T) {
	routes := []Route{
		{ID: "ui", Host: "ui.example.com"},
		{ID: "ui", Host: "ui.example.com"},
		{ID: "ui", Host: "ui-2.example.com"},
	}

	assert.Equal(t, map[string][]string{"ui": {"ui.example.com", "ui-2.example.com"}}, HostsByService(routes))
}
