package tenant

import (
	"testing"
	"time"

	"github.com/netcracker/qubership-core-lib-go/v3/configloader"
	"github.com/stretchr/testify/assert"
)

func TestFilePathDefaults(t *testing.T) {
	configloader.Init()
	defer configloader.Init()

	assert.Equal(t, DefaultFilePath, FilePath())
}

func TestFilePathFromEnvironment(t *testing.T) {
	t.Setenv("TENANT_FILE", "/tmp/tenants.json")
	configloader.Init(configloader.EnvPropertySource())
	defer configloader.Init()

	assert.Equal(t, "/tmp/tenants.json", FilePath())
}

func TestReloadIntervalDefaults(t *testing.T) {
	configloader.Init()
	defer configloader.Init()

	assert.Equal(t, DefaultReloadInterval, ReloadInterval())
}

func TestReloadIntervalFromEnvironment(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected time.Duration
	}{
		{name: "duration", value: "5s", expected: 5 * time.Second},
		{name: "minutes", value: "2m", expected: 2 * time.Minute},
		{name: "not a duration", value: "often", expected: DefaultReloadInterval},
		{name: "without a unit", value: "30", expected: DefaultReloadInterval},
		{name: "zero", value: "0s", expected: DefaultReloadInterval},
		{name: "negative", value: "-5s", expected: DefaultReloadInterval},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("TENANT_RELOAD_INTERVAL", test.value)
			configloader.Init(configloader.EnvPropertySource())
			defer configloader.Init()

			assert.Equal(t, test.expected, ReloadInterval())
		})
	}
}
