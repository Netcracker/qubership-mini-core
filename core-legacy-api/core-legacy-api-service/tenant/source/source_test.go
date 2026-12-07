package source

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const twoTenants = `[
	{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
	{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
	 "domainName": "api-spec-probe", "namespace": "junit-in-k8s"}
]`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	tenants, err := Load(path)
	require.NoError(t, err)
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
	assert.Equal(t, "probe", tenants[1].Name)
	assert.Equal(t, model.StatusActive, tenants[1].Status)
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	assert.Error(t, err)
}

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []model.Tenant
	}{
		{
			name:    "valid tenants keep their order and every field",
			content: twoTenants,
			expected: []model.Tenant{
				{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "default", Status: model.StatusActive},
				{
					ExternalID: "1eb04a1e-80da-413a-af2d-628960becca7",
					Name:       "probe",
					DomainName: "api-spec-probe",
					Namespace:  "junit-in-k8s",
					Status:     model.StatusActive,
				},
			},
		},
		{
			name:     "entry without externalId is served with an empty value",
			content:  `[{"name": "default", "namespace": "ns"}]`,
			expected: []model.Tenant{{Name: "default", Namespace: "ns", Status: model.StatusActive}},
		},
		{
			name:    "entry without name is served as written",
			content: `[{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0"}, {"name": "default"}]`,
			expected: []model.Tenant{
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
			expected: []model.Tenant{
				{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "first", Status: model.StatusActive},
				{ExternalID: "38DD47AB-487F-4521-B74F-795FC41D5DE0", Name: "second", Status: model.StatusActive},
			},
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

func TestParseRejectsBrokenJSON(t *testing.T) {
	_, err := parse([]byte(`[{"name": `))
	assert.Error(t, err)
}

func TestParseRejectsNonArray(t *testing.T) {
	_, err := parse([]byte(`{"name": "default"}`))
	assert.Error(t, err)
}

func TestChangesEmitsTheFileThenEveryChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	changes := Changes(ctx, path)

	initial := receive(t, changes)
	require.Len(t, initial, 2)
	assert.Equal(t, "default", initial[0].Name)

	writeFile(t, path, `[{"externalId": "6a1f6f0e-4f0e-4b1f-9f2b-0f8f1d3c9a11", "name": "gamma"}]`)

	next := receive(t, changes)
	require.Len(t, next, 1)
	assert.Equal(t, "gamma", next[0].Name)
}

func TestChangesKeepsTheLastListOnABrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	changes := Changes(ctx, path)
	require.Len(t, receive(t, changes), 2)

	writeFile(t, path, `not json`)

	select {
	case tenants, ok := <-changes:
		t.Fatalf("a broken file must not be published, got %v (open=%v)", tenants, ok)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestChangesStopsWhenTheDirectoryCannotBeWatched(t *testing.T) {
	changes := Changes(context.Background(), filepath.Join(t.TempDir(), "absent-dir", "tenants.json"))

	select {
	case _, ok := <-changes:
		assert.False(t, ok, "the channel is closed when the directory cannot be watched")
	case <-time.After(2 * time.Second):
		t.Fatal("Changes did not close the channel")
	}
}

func TestChangesStopsOnCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	changes := Changes(ctx, path)
	require.Len(t, receive(t, changes), 2)

	cancel()

	select {
	case _, ok := <-changes:
		assert.False(t, ok, "the channel is closed after the context is cancelled")
	case <-time.After(2 * time.Second):
		t.Fatal("Changes did not close the channel")
	}
}

func receive(t *testing.T, changes <-chan []model.Tenant) []model.Tenant {
	t.Helper()

	select {
	case tenants, ok := <-changes:
		require.True(t, ok, "the channel was closed")
		return tenants
	case <-time.After(3 * time.Second):
		t.Fatal("no tenant list arrived")
		return nil
	}
}
