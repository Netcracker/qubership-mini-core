package routes

import "github.com/netcracker/qubership-core-lib-go/v3/configloader"

const (
	// DefaultFilePath is where the routes file lives: next to tenants.json, in the ConfigMap the Helm chart mounts.
	DefaultFilePath = "/etc/tenants/routes.json"
	// DefaultProtocol is the scheme of the URLs when a request does not name one.
	DefaultProtocol = "https"
)

// FilePath is the path of the routes file, tenant.routes.file, or DefaultFilePath when it is not set. The old
// site.routes.file key is still read so an existing deployment keeps its override.
func FilePath() string {
	if path := configloader.GetOrDefaultString("tenant.routes.file", ""); path != "" {
		return path
	}
	return configloader.GetOrDefaultString("site.routes.file", DefaultFilePath)
}

// DefaultCommonFilePath is where the chart mounts the tenant-manager-configs ConfigMap, which holds the common hosts in
// common-external-routes.json.
const DefaultCommonFilePath = "/etc/tenant-manager-configs/common-external-routes.json"

// CommonFilePath is the path of common-external-routes.json, tenant.common.file, or DefaultCommonFilePath when it is
// not set. The old site.common.file key is still read for compatibility.
func CommonFilePath() string {
	if path := configloader.GetOrDefaultString("tenant.common.file", ""); path != "" {
		return path
	}
	return configloader.GetOrDefaultString("site.common.file", DefaultCommonFilePath)
}

// Protocol is the default URL scheme, cloud.protocol (the CLOUD_PROTOCOL chart parameter), or DefaultProtocol.
func Protocol() string {
	return configloader.GetOrDefaultString("cloud.protocol", DefaultProtocol)
}
