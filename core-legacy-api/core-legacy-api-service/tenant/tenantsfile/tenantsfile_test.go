package tenantsfile

import (
	"testing"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/routes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCanonicalObjectFlattensAndNormalizesRoutes(t *testing.T) {
	doc, err := Parse([]byte(`{
		"tenants": [
			{"tenantId": "tenant-1", "name": "first", "namespace": "ns-1",
			 "routes": [{"id": "portal", "host": "portal.example.com"}]},
			{"tenantId": "", "name": "no-id",
			 "routes": [{"id": "skipped", "host": "skipped.example.com"}]}
		],
		"routes": [
			{"id": "common", "host": "common.example.com"},
			{"id": "broken"}
		]
	}`))
	require.NoError(t, err)
	require.Len(t, doc.Tenants, 2)
	assert.Equal(t, Tenant{
		TenantID: "tenant-1", Name: "first", Namespace: "ns-1",
		Routes: []routes.Route{{ID: "portal", Host: "portal.example.com"}},
	}, doc.Tenants[0])
	assert.Equal(t, []routes.Route{
		{ID: "common", Name: "common", Host: "common.example.com"},
		{ID: "portal", Name: "portal", Host: "portal.example.com", Tenant: "tenant-1"},
	}, doc.Routes)
}

func TestParseBareTenantsArrayKeepsNestedRoutes(t *testing.T) {
	doc, err := Parse([]byte(`[
		{"tenantId": "tenant-1", "name": "first",
		 "routes": [{"id": "portal", "host": "portal.example.com"}]}
	]`))
	require.NoError(t, err)
	require.Len(t, doc.Tenants, 1)
	assert.Equal(t, []routes.Route{
		{ID: "portal", Name: "portal", Host: "portal.example.com", Tenant: "tenant-1"},
	}, doc.Routes)
}

func TestParseRequiresTenantsKeyInObject(t *testing.T) {
	for name, content := range map[string]string{
		"empty object":          `{}`,
		"only routes":           `{"routes": []}`,
		"missing tenants field": `{"name": "default"}`,
		"null tenants":          `{"tenants": null}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(content))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "tenants key is required")
		})
	}
}

func TestParseRejectsDeprecatedDomainNameInBothShapes(t *testing.T) {
	for name, content := range map[string]string{
		"object":     `{"tenants": [{"tenantId": "tenant-1", "domainName": "old.example.com"}]}`,
		"bare array": `[{"tenantId": "tenant-1", "domainName": ""}]`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse([]byte(content))
			require.Error(t, err)
			assert.Contains(t, err.Error(), "domainName is deprecated and no longer supported")
		})
	}
}
