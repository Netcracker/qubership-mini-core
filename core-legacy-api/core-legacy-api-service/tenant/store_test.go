package tenant

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const twoTenants = `[
	{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
	{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
	 "domainName": "api-spec-probe", "namespace": "junit-in-k8s"}
]`

func newLoadedStore(t *testing.T, content string) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tenants.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	store := NewStore(path)
	published, err := store.Reload()
	require.NoError(t, err)
	require.True(t, published)
	return store, path
}

func TestSnapshotList(t *testing.T) {
	store, _ := newLoadedStore(t, twoTenants)

	tenants := store.Snapshot().List()
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
	assert.Equal(t, "probe", tenants[1].Name)
}

func TestSnapshotListOfEmptyStore(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "tenants.json"))

	assert.Equal(t, []Tenant{}, store.Snapshot().List())
}

func TestSnapshotByExternalID(t *testing.T) {
	store, _ := newLoadedStore(t, twoTenants)

	tests := []struct {
		name     string
		id       string
		expected string
		found    bool
	}{
		{name: "canonical uuid", id: "38dd47ab-487f-4521-b74f-795fc41d5de0", expected: "default", found: true},
		{name: "upper case uuid", id: "38DD47AB-487F-4521-B74F-795FC41D5DE0", expected: "default", found: true},
		{name: "unknown uuid", id: "11111111-1111-1111-1111-111111111111", found: false},
		{name: "not a uuid", id: "foobar", found: false},
		{name: "empty value", id: "", found: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tenant, found := store.Snapshot().ByExternalID(test.id)
			assert.Equal(t, test.found, found)
			assert.Equal(t, test.expected, tenant.Name)
		})
	}
}

func TestSnapshotByDNS(t *testing.T) {
	store, _ := newLoadedStore(t, twoTenants)

	tests := []struct {
		name     string
		value    string
		expected string
		found    bool
	}{
		{name: "name", value: "default", expected: "default", found: true},
		{name: "name ignoring case", value: "DEFAULT", expected: "default", found: true},
		{name: "domainName", value: "api-spec-probe", expected: "probe", found: true},
		{name: "domainName ignoring case", value: "API-SPEC-PROBE", expected: "probe", found: true},
		{name: "namespace is not matched", value: "junit-in-k8s", found: false},
		{name: "unknown name", value: "unknown", found: false},
		{name: "empty value", value: "", found: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tenant, found := store.Snapshot().ByDNS(test.value)
			assert.Equal(t, test.found, found)
			assert.Equal(t, test.expected, tenant.Name)
		})
	}
}

func TestReloadSkipsUnchangedContent(t *testing.T) {
	store, _ := newLoadedStore(t, twoTenants)

	published, err := store.Reload()
	require.NoError(t, err)
	assert.False(t, published)
}

func TestReloadPublishesNewContent(t *testing.T) {
	store, path := newLoadedStore(t, twoTenants)

	require.NoError(t, os.WriteFile(path, []byte(`[{"name": "only"}]`), 0o600))
	published, err := store.Reload()
	require.NoError(t, err)
	require.True(t, published)

	tenants := store.Snapshot().List()
	require.Len(t, tenants, 1)
	assert.Equal(t, "only", tenants[0].Name)
}

func TestReloadKeepsPreviousSnapshotOnBrokenContent(t *testing.T) {
	store, path := newLoadedStore(t, twoTenants)

	require.NoError(t, os.WriteFile(path, []byte(`[{"name": `), 0o600))
	published, err := store.Reload()
	assert.Error(t, err)
	assert.False(t, published)

	assert.Len(t, store.Snapshot().List(), 2)

	require.NoError(t, os.Remove(path))
	published, err = store.Reload()
	assert.Error(t, err)
	assert.False(t, published)

	assert.Len(t, store.Snapshot().List(), 2)
}

func TestSnapshotIsImmutable(t *testing.T) {
	store, path := newLoadedStore(t, twoTenants)
	before := store.Snapshot()

	require.NoError(t, os.WriteFile(path, []byte(`[{"name": "only"}]`), 0o600))
	_, err := store.Reload()
	require.NoError(t, err)

	assert.Len(t, before.List(), 2, "a snapshot taken before the swap keeps its tenants")
	assert.Len(t, store.Snapshot().List(), 1)
}

func TestStartupWithMissingFile(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "absent.json"))

	published, err := store.Reload()
	assert.Error(t, err)
	assert.False(t, published)
	assert.Equal(t, []Tenant{}, store.Snapshot().List())
}
