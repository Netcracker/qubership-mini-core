package tenant

import (
	"os"

	routeregistration "github.com/netcracker/qubership-core-lib-go-rest-utils/v2/route-registration"
)

// routes are the read API paths with the route types tenant-manager declares on its three v4 controllers: the internal
// controller on the root path, the private controller on /manage, and the public controller on /registration.
var routes = []routeregistration.Route{
	{From: "/api/v4/tenant-manager", To: "/api/v4/tenant-manager", RouteType: routeregistration.Internal},
	{From: "/api/v4/tenant-manager/manage", To: "/api/v4/tenant-manager/manage", RouteType: routeregistration.Private},
	{From: "/api/v4/tenant-manager/registration", To: "/api/v4/tenant-manager/registration", RouteType: routeregistration.Public},
}

// newRegistrar is the test seam: the registrar has no observable state without a control-plane to answer it.
var newRegistrar = routeregistration.NewRegistrar

// RegisterGatewayRoutes registers routes with the Core mesh. In Istio the registrar is a no-op, because the chart renders
// HTTPRoute resources instead. In a satellite, where the deployer sets BASELINE_ORIGIN, the tenant API is served by the
// baseline through the tenant-manager Service name, so the local process registers nothing.
func RegisterGatewayRoutes() {
	if os.Getenv("BASELINE_ORIGIN") != "" {
		logger.Info("BASELINE_ORIGIN is set: the tenant API is served by the baseline, no routes are registered")
		return
	}

	newRegistrar().WithRoutes(routes...).Register()
}
