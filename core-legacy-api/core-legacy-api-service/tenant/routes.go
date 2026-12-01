package tenant

import (
	"os"

	routeregistration "github.com/netcracker/qubership-core-lib-go-rest-utils/v2/route-registration"
)

// Routes are the read API paths with the route types tenant-manager declares on its three v4 controllers: the internal
// controller on the root path, the private controller on /manage, and the public controller on /registration.
var Routes = []routeregistration.Route{
	{From: "/api/v4/tenant-manager", To: "/api/v4/tenant-manager", RouteType: routeregistration.Internal},
	{From: "/api/v4/tenant-manager/manage", To: "/api/v4/tenant-manager/manage", RouteType: routeregistration.Private},
	{From: "/api/v4/tenant-manager/registration", To: "/api/v4/tenant-manager/registration", RouteType: routeregistration.Public},
}

// RegisterGatewayRoutes registers Routes with the Core mesh. In Istio the registrar is a no-op, because the chart
// renders HTTPRoute resources instead. In a satellite the tenant API is served by the baseline, which the tenant-manager
// Service name resolves to, so the local process registers nothing.
func RegisterGatewayRoutes() {
	if Satellite() {
		logger.Info("BASELINE_ORIGIN is set: the tenant API is served by the baseline, no routes are registered")
		return
	}

	routeregistration.NewRegistrar().WithRoutes(Routes...).Register()
}

// Satellite reports whether this deployment is a satellite of a composite platform. The deployer sets BASELINE_ORIGIN
// only there; on a baseline it is empty or absent.
func Satellite() bool {
	return os.Getenv("BASELINE_ORIGIN") != ""
}
