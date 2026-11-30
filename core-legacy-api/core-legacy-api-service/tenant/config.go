package tenant

import (
	"time"

	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
)

const (
	// DefaultFilePath is where the Helm chart mounts the tenants ConfigMap.
	DefaultFilePath = "/etc/tenants/tenants.json"
	// DefaultReloadInterval is the fallback re-read period used when the property is not set or cannot be parsed.
	DefaultReloadInterval = 30 * time.Second
)

var configLogger = logging.GetLogger("TenantConfig")

// FilePath is the path of the tenants file, tenant.file, or DefaultFilePath when it is not set.
func FilePath() string {
	return configloader.GetOrDefaultString("tenant.file", DefaultFilePath)
}

// ReloadInterval is the fallback re-read period, tenant.reload.interval, accepted as a Go duration. An unparseable or
// non-positive value falls back to DefaultReloadInterval.
func ReloadInterval() time.Duration {
	value := configloader.GetOrDefaultString("tenant.reload.interval", "")
	if value == "" {
		return DefaultReloadInterval
	}

	interval, err := time.ParseDuration(value)
	if err != nil || interval <= 0 {
		configLogger.Warnf("Ignoring tenant.reload.interval %q, using %s", value, DefaultReloadInterval)
		return DefaultReloadInterval
	}
	return interval
}
