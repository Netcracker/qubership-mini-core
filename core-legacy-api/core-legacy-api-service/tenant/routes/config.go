package routes

import "github.com/netcracker/qubership-core-lib-go/v3/configloader"

const (
	// DefaultProtocol is the scheme of the URLs when a request does not name one.
	DefaultProtocol = "https"
)

// DefaultCommonFilePath is where the deployment mounts the tenant-manager-configs ConfigMap, which holds the common hosts in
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
