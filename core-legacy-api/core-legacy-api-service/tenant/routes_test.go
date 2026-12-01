package tenant

import (
	"testing"

	routeregistration "github.com/netcracker/qubership-core-lib-go-rest-utils/v2/route-registration"
	"github.com/stretchr/testify/assert"
)

func TestRoutes(t *testing.T) {
	expected := []routeregistration.Route{
		{From: "/api/v4/tenant-manager", To: "/api/v4/tenant-manager", RouteType: routeregistration.Internal},
		{From: "/api/v4/tenant-manager/manage", To: "/api/v4/tenant-manager/manage", RouteType: routeregistration.Private},
		{From: "/api/v4/tenant-manager/registration", To: "/api/v4/tenant-manager/registration", RouteType: routeregistration.Public},
	}

	assert.Equal(t, expected, Routes)
}

func TestSatellite(t *testing.T) {
	t.Setenv("BASELINE_ORIGIN", "")
	assert.False(t, Satellite())

	t.Setenv("BASELINE_ORIGIN", "baseline-origin")
	assert.True(t, Satellite())
}
