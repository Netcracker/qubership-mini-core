package site

import (
	"testing"

	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/stretchr/testify/assert"
)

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

func TestCommonFilePathDefaultsToTheTenantManagerConfigsMount(t *testing.T) {
	configloader.Init()
	defer configloader.Init()

	assert.Equal(t, DefaultCommonFilePath, CommonFilePath())
	assert.Equal(t, "/etc/tenant-manager-configs/common-external-routes.json", CommonFilePath())
}
