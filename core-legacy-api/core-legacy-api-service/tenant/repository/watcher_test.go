package repository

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

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	tenants, err := New(path).Load()
	require.NoError(t, err)
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
	assert.Equal(t, "probe", tenants[1].Name)
	assert.Equal(t, model.StatusActive, tenants[1].Status)
}

func TestLoadMissingFile(t *testing.T) {
	tenants, err := New(filepath.Join(t.TempDir(), "absent.json")).Load()

	require.NoError(t, err, "a tenants file that is not mounted is a normal state")
	assert.Empty(t, tenants)
}

func TestLoadReportsARealReadFailure(t *testing.T) {
	_, err := New(t.TempDir()).Load() // a directory, not a file

	require.Error(t, err)
	assert.False(t, missing(err), "a failure that is not about a missing file is a real problem")
}

func TestParse(t *testing.T) {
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
					DomainName: "api-spec-probe",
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

func TestStartReportsAMissingDirectoryAsNotMounted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent-dir", "tenants.json")

	err := New(path).Start(context.Background(), func([]*model.Tenant) {})

	require.Error(t, err)
	assert.True(t, missing(err), "a tenants directory that is not mounted is a normal state")
}

func TestStartKeepsTheLastListWhenTheFileIsRemoved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	writeFile(t, path, twoTenants)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	delivered := make(chan []*model.Tenant, 8)
	require.NoError(t, New(path).Start(ctx, func(tenants []*model.Tenant) { delivered <- tenants }))
	require.Len(t, receive(t, delivered), 2)

	// An unmounted file is not a failure: the list that was served stays as it is.
	require.NoError(t, os.Remove(path))

	select {
	case tenants := <-delivered:
		t.Fatalf("a file that is gone must not hand over a list, got %v", tenants)
	case <-time.After(300 * time.Millisecond):
	}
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
	 "domainName": "api-spec-probe", "namespace": "junit-in-k8s"}
]`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
