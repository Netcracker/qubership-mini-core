package repository

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenantsFile)

	tenants, err := New(path).Load()
	require.NoError(t, err)
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
	assert.Equal(t, "probe", tenants[1].Name)
	assert.Equal(t, model.StatusActive, tenants[1].Status)
}

func TestLoadKeepsReadingTheOlderTenantsArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	tenants, err := New(path).Load()

	require.NoError(t, err)
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
}

// A deployment that does not mount the ConfigMap has no file, and that is a normal state, not a failure: the repository
// reports no tenants.
func TestLoadTreatsAMissingFileAsNoTenants(t *testing.T) {
	tenants, err := New(filepath.Join(t.TempDir(), "absent.json")).Load()

	require.NoError(t, err)
	require.NotNil(t, tenants, "no tenants is an empty list, which the API sends as [], never as null")
	assert.Empty(t, tenants)
}

func TestLoadReportsARealReadFailure(t *testing.T) {
	_, err := New(t.TempDir()).Load() // a directory, not a file

	require.Error(t, err)
	assert.False(t, errors.Is(err, fs.ErrNotExist), "a failure that is not about a missing file is a real problem")
}

func TestLoadEntries(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []*model.Tenant
	}{
		{
			name:    "valid tenants keep their order and every field",
			content: twoTenants,
			expected: []*model.Tenant{
				{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "default", Status: model.StatusActive},
				{
					ExternalID: "1eb04a1e-80da-413a-af2d-628960becca7",
					Name:       "probe",
					Namespace:  "junit-in-k8s",
					Status:     model.StatusActive,
				},
			},
		},
		{
			name:     "entry without externalId is served with an empty value",
			content:  `[{"name": "default", "namespace": "ns"}]`,
			expected: []*model.Tenant{{Name: "default", Namespace: "ns", Status: model.StatusActive}},
		},
		{
			name:    "entry without name is served as written",
			content: `[{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0"}, {"name": "default"}]`,
			expected: []*model.Tenant{
				{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Status: model.StatusActive},
				{Name: "default", Status: model.StatusActive},
			},
		},
		{
			name: "repeated entries are both served",
			content: `[
				{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "first"},
				{"externalId": "38DD47AB-487F-4521-B74F-795FC41D5DE0", "name": "second"}
			]`,
			expected: []*model.Tenant{
				{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "first", Status: model.StatusActive},
				{ExternalID: "38DD47AB-487F-4521-B74F-795FC41D5DE0", Name: "second", Status: model.StatusActive},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tenants.json")
			writeFile(t, path, test.content)

			tenants, err := New(path).Load()
			require.NoError(t, err)
			assert.Equal(t, test.expected, tenants)
		})
	}
}

func TestLoadRejectsBrokenJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, `[{"name": `)

	_, err := New(path).Load()
	assert.Error(t, err)
}

func TestLoadRejectsNonArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, `{"name": "default"}`)

	_, err := New(path).Load()
	assert.Error(t, err)
}

func TestLoadRejectsDeprecatedDomainName(t *testing.T) {
	for name, content := range map[string]string{
		"object file": `{"tenants": [{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default", "domainName": "acme.example.com"}]}`,
		"bare array":  `[{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default", "domainName": ""}]`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tenants.json")
			writeFile(t, path, content)

			_, err := New(path).Load()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "domainName is deprecated")
		})
	}
}

func TestStartDeliversTheFileThenEveryChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	delivered := make(chan []*model.Tenant, 8)
	require.NoError(t, New(path).Start(ctx, func(tenants []*model.Tenant) { delivered <- tenants }))

	initial := receive(t, delivered)
	require.Len(t, initial, 2)
	assert.Equal(t, "default", initial[0].Name)

	writeFile(t, path, `[{"externalId": "6a1f6f0e-4f0e-4b1f-9f2b-0f8f1d3c9a11", "name": "gamma"}]`)

	next := receive(t, delivered)
	require.Len(t, next, 1)
	assert.Equal(t, "gamma", next[0].Name)
}

func TestStartDeliversNothingForABrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	delivered := make(chan []*model.Tenant, 8)
	require.NoError(t, New(path).Start(ctx, func(tenants []*model.Tenant) { delivered <- tenants }))
	require.Len(t, receive(t, delivered), 2)

	writeFile(t, path, `not json`)

	select {
	case tenants := <-delivered:
		t.Fatalf("a broken file must not be handed over, got %v", tenants)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestStartReportsAMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent-dir", "tenants.json")

	err := New(path).Start(context.Background(), func([]*model.Tenant) {})

	require.Error(t, err, "a directory that cannot be watched is reported to the caller")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

// A file that goes away is no longer in the mount, so the repository hands over no tenants: the store then serves an
// empty list rather than one the file no longer backs.
func TestStartDeliversNoTenantsWhenTheFileIsRemoved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	delivered := make(chan []*model.Tenant, 8)
	require.NoError(t, New(path).Start(ctx, func(tenants []*model.Tenant) { delivered <- tenants }))
	require.Len(t, receive(t, delivered), 2)

	require.NoError(t, os.Remove(path))

	tenants := receive(t, delivered)
	require.NotNil(t, tenants, "no tenants is an empty list, which the API sends as [], never as null")
	assert.Empty(t, tenants, "a file that is gone means no tenants")
}

func TestStartStopsOnCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	delivered := make(chan []*model.Tenant, 8)
	require.NoError(t, New(path).Start(ctx, func(tenants []*model.Tenant) { delivered <- tenants }))
	require.Len(t, receive(t, delivered), 2)

	cancel()
	time.Sleep(50 * time.Millisecond) // let the loop see the cancellation before the change lands

	writeFile(t, path, `[{"externalId": "6a1f6f0e-4f0e-4b1f-9f2b-0f8f1d3c9a11", "name": "gamma"}]`)

	select {
	case tenants := <-delivered:
		t.Fatalf("a cancelled watcher must deliver nothing, got %v", tenants)
	case <-time.After(300 * time.Millisecond):
	}
}

func receive(t *testing.T, delivered <-chan []*model.Tenant) []*model.Tenant {
	t.Helper()

	select {
	case tenants := <-delivered:
		return tenants
	case <-time.After(3 * time.Second):
		t.Fatal("no tenant list arrived")
		return nil
	}
}

const twoTenants = `[
	{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
	{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
	 "namespace": "junit-in-k8s"}
]`

const twoTenantsFile = `{
	"tenants": [
		{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
		{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
		 "namespace": "junit-in-k8s",
		 "routes": [{"id": "portal", "host": "portal.example.com"}]}
	],
	"routes": [
		{"id": "public-gateway-service", "name": "Public Gateway", "host": "pgw.example.com"}
	]
}`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
