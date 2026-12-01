package tenant

import (
	"testing"

	routeregistration "github.com/netcracker/qubership-core-lib-go-rest-utils/v2/route-registration"
	"github.com/stretchr/testify/assert"
)

// recordingRegistrar stands in for the library's registrar, which sends its routes to a control-plane.
type recordingRegistrar struct {
	withRoutes []routeregistration.Route
	registered bool
}

func (r *recordingRegistrar) WithRoutes(routes ...routeregistration.Route) routeregistration.Registrar {
	r.withRoutes = append(r.withRoutes, routes...)
	return r
}

func (r *recordingRegistrar) Register() {
	r.registered = true
}

func TestRegisterGatewayRoutes(t *testing.T) {
	original := newRegistrar
	t.Cleanup(func() { newRegistrar = original })

	baseline := &recordingRegistrar{}
	newRegistrar = func() routeregistration.Registrar { return baseline }
	t.Setenv("BASELINE_ORIGIN", "")

	RegisterGatewayRoutes()

	assert.True(t, baseline.registered)
	assert.Equal(t, routes, baseline.withRoutes)

	satellite := &recordingRegistrar{}
	newRegistrar = func() routeregistration.Registrar { return satellite }
	t.Setenv("BASELINE_ORIGIN", "baseline-origin")

	RegisterGatewayRoutes()

	assert.False(t, satellite.registered)
	assert.Empty(t, satellite.withRoutes)
}

func TestRoutes(t *testing.T) {
	expected := []routeregistration.Route{
		{From: "/api/v4/tenant-manager", To: "/api/v4/tenant-manager", RouteType: routeregistration.Internal},
		{From: "/api/v4/tenant-manager/manage", To: "/api/v4/tenant-manager/manage", RouteType: routeregistration.Private},
		{From: "/api/v4/tenant-manager/registration", To: "/api/v4/tenant-manager/registration", RouteType: routeregistration.Public},
	}

	assert.Equal(t, expected, routes)
}
