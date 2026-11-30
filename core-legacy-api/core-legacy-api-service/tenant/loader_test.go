package tenant

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stringPtr(value string) *string {
	return &value
}

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []Tenant
	}{
		{
			name: "valid tenants keep their order and every field",
			content: `[
				{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
				{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
				 "domainName": "api-spec-probe", "namespace": "junit-in-k8s"}
			]`,
			expected: []Tenant{
				{
					ExternalID: stringPtr("38dd47ab-487f-4521-b74f-795fc41d5de0"),
					Name:       "default",
					Status:     StatusActive,
				},
				{
					ExternalID: stringPtr("1eb04a1e-80da-413a-af2d-628960becca7"),
					Name:       "probe",
					DomainName: stringPtr("api-spec-probe"),
					Namespace:  stringPtr("junit-in-k8s"),
					Status:     StatusActive,
				},
			},
		},
		{
			name:    "entry without name is dropped",
			content: `[{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0"}, {"name": "default"}]`,
			expected: []Tenant{
				{Name: "default", Status: StatusActive},
			},
		},
		{
			name:    "entry with empty name is dropped",
			content: `[{"name": ""}, {"name": "default"}]`,
			expected: []Tenant{
				{Name: "default", Status: StatusActive},
			},
		},
		{
			name:    "entry without externalId is served",
			content: `[{"name": "default", "namespace": "ns"}]`,
			expected: []Tenant{
				{Name: "default", Namespace: stringPtr("ns"), Status: StatusActive},
			},
		},
		{
			name:    "empty externalId is served as null",
			content: `[{"externalId": "", "name": "default"}]`,
			expected: []Tenant{
				{Name: "default", Status: StatusActive},
			},
		},
		{
			name: "repeated externalId keeps the first entry",
			content: `[
				{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "first"},
				{"externalId": "38DD47AB-487F-4521-B74F-795FC41D5DE0", "name": "second"}
			]`,
			expected: []Tenant{
				{
					ExternalID: stringPtr("38dd47ab-487f-4521-b74f-795fc41d5de0"),
					Name:       "first",
					Status:     StatusActive,
				},
			},
		},
		{
			name: "name colliding with an earlier domainName is dropped",
			content: `[
				{"name": "first", "domainName": "api-spec-probe"},
				{"name": "api-spec-probe"}
			]`,
			expected: []Tenant{
				{
					Name:       "first",
					DomainName: stringPtr("api-spec-probe"),
					Status:     StatusActive,
				},
			},
		},
		{
			name: "domainName colliding with an earlier name is dropped",
			content: `[
				{"name": "first"},
				{"name": "second", "domainName": "FIRST"}
			]`,
			expected: []Tenant{
				{Name: "first", Status: StatusActive},
			},
		},
		{
			name: "duplicate name ignoring case is dropped",
			content: `[
				{"name": "first"},
				{"name": "First"}
			]`,
			expected: []Tenant{
				{Name: "first", Status: StatusActive},
			},
		},
		{
			name:    "status in the file is ignored",
			content: `[{"name": "default", "status": "SUSPENDED"}]`,
			expected: []Tenant{
				{Name: "default", Status: StatusActive},
			},
		},
		{
			name:    "unknown keys are ignored",
			content: `[{"name": "default", "objectId": "c34e7923-6cfd-48bb-ace7-aa257f34092c", "services": [], "assets": {}}]`,
			expected: []Tenant{
				{Name: "default", Status: StatusActive},
			},
		},
		{
			name:     "empty array",
			content:  `[]`,
			expected: []Tenant{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tenants, err := parse([]byte(test.content))
			require.NoError(t, err)
			assert.Equal(t, test.expected, tenants)
		})
	}
}

func TestParseRejectsNonArray(t *testing.T) {
	_, err := parse([]byte(`{"tenants": []}`))
	assert.Error(t, err)
}

func TestParseRejectsBrokenJSON(t *testing.T) {
	_, err := parse([]byte(`[{"name": "default"`))
	assert.Error(t, err)
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	require.NoError(t, os.WriteFile(path,
		[]byte(`[{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"}]`), 0o600))

	tenants, err := Load(path)
	require.NoError(t, err)
	require.Len(t, tenants, 1)
	assert.Equal(t, "default", tenants[0].Name)
	assert.Equal(t, StatusActive, tenants[0].Status)
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	assert.Error(t, err)
	assert.True(t, os.IsNotExist(err))
}
