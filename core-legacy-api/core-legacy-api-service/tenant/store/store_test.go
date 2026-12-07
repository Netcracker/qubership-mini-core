package store

import (
	"testing"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	defaultTenant = &model.Tenant{
		ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0",
		Name:       "default",
		Status:     model.StatusActive,
	}
	probeTenant = &model.Tenant{
		ExternalID: "1eb04a1e-80da-413a-af2d-628960becca7",
		Name:       "probe",
		DomainName: "api-spec-probe",
		Namespace:  "junit-in-k8s",
		Status:     model.StatusActive,
	}
	twoTenants = []*model.Tenant{defaultTenant, probeTenant}
)

func newLoaded(tenants ...*model.Tenant) *Store {
	store := New()
	store.Reload(tenants)
	return store
}

func TestList(t *testing.T) {
	store := newLoaded(twoTenants...)

	tenants := store.List()
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
	assert.Equal(t, "probe", tenants[1].Name)
}

func TestListOfEmptyStore(t *testing.T) {
	assert.Equal(t, []*model.Tenant{}, New().List())
}

func TestListIsACopy(t *testing.T) {
	store := newLoaded(twoTenants...)

	listed := store.List()
	listed[0] = nil

	assert.Equal(t, "default", store.List()[0].Name, "a caller cannot change the slice the store serves")

	store.Reload([]*model.Tenant{{Name: "only"}})
	assert.Len(t, listed, 2, "a list taken before the swap keeps its tenants")
}

func TestByExternalID(t *testing.T) {
	store := newLoaded(twoTenants...)

	tests := []struct {
		name     string
		id       string
		expected string
		found    bool
	}{
		{name: "uuid", id: "38dd47ab-487f-4521-b74f-795fc41d5de0", expected: "default", found: true},
		{name: "upper case uuid", id: "38DD47AB-487F-4521-B74F-795FC41D5DE0", expected: "default", found: true},
		{name: "unknown uuid", id: "11111111-1111-1111-1111-111111111111", found: false},
		{name: "not a uuid", id: "foobar", found: false},
		{name: "empty value", id: "", found: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tenant, found := store.ByExternalID(test.id)
			assert.Equal(t, test.found, found)
			if !found {
				assert.Nil(t, tenant, "a miss must not hand back a tenant")
				return
			}
			assert.Equal(t, test.expected, tenant.Name)
		})
	}
}

func TestByDNS(t *testing.T) {
	store := newLoaded(twoTenants...)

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
			tenant, found := store.ByDNS(test.value)
			assert.Equal(t, test.found, found)
			if !found {
				assert.Nil(t, tenant, "a miss must not hand back a tenant")
				return
			}
			assert.Equal(t, test.expected, tenant.Name)
		})
	}
}

func TestByDNSPrefersTheNameOverTheDomainName(t *testing.T) {
	named := &model.Tenant{ExternalID: "a", Name: "shared"}
	domained := &model.Tenant{ExternalID: "b", Name: "other", DomainName: "shared"}

	store := newLoaded(named, domained)

	tenant, found := store.ByDNS("shared")
	require.True(t, found)
	assert.Equal(t, "a", tenant.ExternalID, "a name match wins even when a later entry carries the value as a domainName")
}

func TestLastEntryWinsForADuplicateKey(t *testing.T) {
	store := newLoaded(
		&model.Tenant{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "first"},
		&model.Tenant{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "second"},
	)

	tenant, found := store.ByExternalID("38dd47ab-487f-4521-b74f-795fc41d5de0")
	require.True(t, found)
	assert.Equal(t, "second", tenant.Name)
}

func TestReloadReplacesTheList(t *testing.T) {
	store := newLoaded(twoTenants...)

	store.Reload([]*model.Tenant{{Name: "only"}})

	tenants := store.List()
	require.Len(t, tenants, 1)
	assert.Equal(t, "only", tenants[0].Name)
}

func TestReloadAcceptsNil(t *testing.T) {
	store := newLoaded(twoTenants...)

	store.Reload(nil)

	assert.Equal(t, []*model.Tenant{}, store.List())
}
