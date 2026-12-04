package service

import (
	"strings"
	"testing"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant"
	"github.com/stretchr/testify/assert"
)

func TestServiceNameIsLowerCaseAndAtMost63Characters(t *testing.T) {
	assert.Equal(t, "tenant-probe", serviceName(tenant.Tenant{Name: "Probe"}))
	assert.Len(t, serviceName(tenant.Tenant{Name: strings.Repeat("A", 70)}), 63)
}

func TestForwardedProtocolUsesTheFirstValue(t *testing.T) {
	assert.Equal(t, "http", forwardedProtocol("HTTP, https", "https"))
	assert.Equal(t, "https", forwardedProtocol("", "https"))
}
