package tenant

import (
	"strings"
	"sync/atomic"
)

// Snapshot is an immutable view of the served tenants. A request takes it once and uses it for the whole request.
type Snapshot struct {
	tenants      []Tenant
	byExternalID map[string]Tenant
	byDNS        map[string]Tenant
}

func newSnapshot(tenants []Tenant) *Snapshot {
	if tenants == nil {
		tenants = []Tenant{}
	}

	snapshot := &Snapshot{
		tenants:      tenants,
		byExternalID: make(map[string]Tenant, len(tenants)),
		byDNS:        make(map[string]Tenant, 2*len(tenants)),
	}

	for _, tenant := range tenants {
		if tenant.ExternalID != "" {
			snapshot.byExternalID[externalIDKey(tenant.ExternalID)] = tenant
		}
		snapshot.byDNS[strings.ToLower(tenant.Name)] = tenant
		if tenant.DomainName != "" {
			snapshot.byDNS[strings.ToLower(tenant.DomainName)] = tenant
		}
	}
	return snapshot
}

// List returns every tenant, in the order the tenants file lists them.
func (s *Snapshot) List() []Tenant {
	return s.tenants
}

// ByExternalID returns the tenant whose external id is id, comparing UUIDs in their canonical form.
func (s *Snapshot) ByExternalID(id string) (Tenant, bool) {
	tenant, found := s.byExternalID[externalIDKey(id)]
	return tenant, found
}

// ByDNS returns the tenant whose name, or failing that whose domain name, is name, ignoring case.
func (s *Snapshot) ByDNS(name string) (Tenant, bool) {
	tenant, found := s.byDNS[strings.ToLower(name)]
	return tenant, found
}

// Store keeps the tenants file as a snapshot. Reload reads the whole file and replaces the snapshot; a read or parse
// failure leaves the previous snapshot in place.
type Store struct {
	path    string
	current atomic.Pointer[Snapshot]
}

// NewStore returns a store with an empty snapshot. Nothing is read until Reload or Watch is called.
func NewStore(path string) *Store {
	store := &Store{path: path}
	store.current.Store(newSnapshot(nil))
	return store
}

// Snapshot returns the currently published snapshot. The value it points to never changes.
func (s *Store) Snapshot() *Snapshot {
	return s.current.Load()
}

// Reload reads the tenants file and publishes it.
func (s *Store) Reload() error {
	tenants, err := Load(s.path)
	if err != nil {
		return err
	}

	s.current.Store(newSnapshot(tenants))
	return nil
}
