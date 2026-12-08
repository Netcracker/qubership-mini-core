package tenantservice

import (
	"context"
	"errors"
	"io/fs"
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

// fakeSnapshots is a file that hands out whatever the test puts there and keeps the function the store follows with.
type fakeSnapshots struct {
	tenants  []*model.Tenant
	loadErr  error
	startErr error

	receive func([]*model.Tenant)
}

func (f *fakeSnapshots) Load() ([]*model.Tenant, error) {
	return f.tenants, f.loadErr
}

func (f *fakeSnapshots) Start(_ context.Context, receive func([]*model.Tenant)) error {
	f.receive = receive
	return f.startErr
}

func newStore(tenantList ...*model.Tenant) *Store {
	store := New(&fakeSnapshots{tenants: tenantList})
	store.Update(tenantList)
	return store
}

func TestStartLoadsTheFileAndTellsTheSubscriber(t *testing.T) {
	snapshots := &fakeSnapshots{tenants: twoTenants}
	store := New(snapshots)

	var told [][]*model.Tenant
	store.Subscribe(func(tenants []*model.Tenant) { told = append(told, tenants) })

	require.NoError(t, store.Start(context.Background()))

	require.Len(t, told, 1, "the first list is handed over before Start returns")
	assert.Len(t, told[0], 2)

	tenants := store.List()
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
}

func TestStartFollowsTheSnapshots(t *testing.T) {
	snapshots := &fakeSnapshots{tenants: twoTenants}
	store := New(snapshots)

	var told [][]*model.Tenant
	store.Subscribe(func(tenants []*model.Tenant) { told = append(told, tenants) })

	require.NoError(t, store.Start(context.Background()))
	require.NotNil(t, snapshots.receive, "the watcher is given the store's Update")

	snapshots.receive([]*model.Tenant{{Name: "only"}})

	require.Len(t, told, 2)
	tenants := store.List()
	require.Len(t, tenants, 1)
	assert.Equal(t, "only", tenants[0].Name)
}

func TestStartWithAFileThatIsNotMounted(t *testing.T) {
	snapshots := &fakeSnapshots{loadErr: fs.ErrNotExist}
	store := New(snapshots)

	var told [][]*model.Tenant
	store.Subscribe(func(tenants []*model.Tenant) { told = append(told, tenants) })

	require.NoError(t, store.Start(context.Background()), "a file that is not mounted is not a failure")

	require.Len(t, told, 1, "an empty list is still handed over, so nobody waits for a file that is not mounted")
	assert.Empty(t, told[0])
	assert.Empty(t, store.List())
}

func TestStartWithARealReadFailure(t *testing.T) {
	snapshots := &fakeSnapshots{loadErr: fs.ErrPermission}
	store := New(snapshots)

	var told [][]*model.Tenant
	store.Subscribe(func(tenants []*model.Tenant) { told = append(told, tenants) })

	err := store.Start(context.Background())

	require.Error(t, err, "a read failure must reach the caller, which stops the process")
	assert.ErrorIs(t, err, fs.ErrPermission)
	assert.Empty(t, told, "nothing is published, so a broken list is never served")
	assert.Empty(t, store.List())
}

func TestStartWithADirectoryThatIsNotMounted(t *testing.T) {
	snapshots := &fakeSnapshots{tenants: twoTenants, startErr: fs.ErrNotExist}
	store := New(snapshots)

	require.NoError(t, store.Start(context.Background()), "a directory that is not mounted is not a failure")

	assert.Len(t, store.List(), 2, "an unmounted directory is no reason to lose the list that was read")
}

func TestStartWithARealFollowFailure(t *testing.T) {
	cause := errors.New("cannot watch")
	snapshots := &fakeSnapshots{tenants: twoTenants, startErr: cause}
	store := New(snapshots)

	err := store.Start(context.Background())

	require.Error(t, err, "a directory that cannot be watched must reach the caller")
	assert.ErrorIs(t, err, cause)
	assert.Len(t, store.List(), 2, "the list that was read is in place before the failure is reported")
}

func TestUpdateTellsTheSubscriber(t *testing.T) {
	store := New(&fakeSnapshots{})

	var told []*model.Tenant
	store.Subscribe(func(tenants []*model.Tenant) { told = tenants })

	store.Update(twoTenants)

	require.Len(t, told, 2)
	assert.Equal(t, "probe", told[1].Name)
}

func TestUpdateWithoutASubscriber(t *testing.T) {
	store := New(&fakeSnapshots{})

	store.Update(twoTenants) // nobody asked to hear about it yet

	assert.Len(t, store.List(), 2)
}

func TestUpdateCopiesTheSlice(t *testing.T) {
	store := New(&fakeSnapshots{})

	next := []*model.Tenant{defaultTenant, probeTenant}
	store.Update(next)
	next[0] = nil

	assert.Equal(t, "default", store.List()[0].Name, "the caller's slice is not the one served")
}

func TestList(t *testing.T) {
	store := newStore(twoTenants...)

	tenants := store.List()
	require.Len(t, tenants, 2)
	assert.Equal(t, "default", tenants[0].Name)
	assert.Equal(t, "probe", tenants[1].Name)
}

func TestListOfEmptyStore(t *testing.T) {
	assert.Equal(t, []*model.Tenant{}, New(&fakeSnapshots{}).List())
}

func TestListIsACopy(t *testing.T) {
	store := newStore(twoTenants...)

	listed := store.List()
	listed[0] = nil

	assert.Equal(t, "default", store.List()[0].Name, "a caller cannot change the slice the store serves")

	store.Update([]*model.Tenant{{Name: "only"}})
	assert.Len(t, listed, 2, "a list taken before the swap keeps its tenants")
}

func TestByExternalID(t *testing.T) {
	store := newStore(twoTenants...)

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
	store := newStore(twoTenants...)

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

	store := newStore(named, domained)

	tenant, found := store.ByDNS("shared")
	require.True(t, found)
	assert.Equal(t, "a", tenant.ExternalID, "a name match wins even when a later entry carries the value as a domainName")
}

func TestFirstEntryWinsForADuplicateKey(t *testing.T) {
	store := newStore(
		&model.Tenant{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "first"},
		&model.Tenant{ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0", Name: "second"},
	)

	tenant, found := store.ByExternalID("38dd47ab-487f-4521-b74f-795fc41d5de0")
	require.True(t, found)
	assert.Equal(t, "first", tenant.Name)
}
