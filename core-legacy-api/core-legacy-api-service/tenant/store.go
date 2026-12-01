package tenant

import (
	"strings"
	"sync/atomic"
)

// file is where the chart mounts the tenants ConfigMap.
const file = "/etc/tenants/tenants.json"

// snapshot is an immutable view of the served tenants, with the indices every lookup needs.
type snapshot struct {
	tenants      []Tenant
	byExternalID map[string]Tenant
	byDNS        map[string]Tenant
}

func newSnapshot(tenants []Tenant) *snapshot {
	if tenants == nil {
		tenants = []Tenant{}
	}

	snapshot := &snapshot{
		tenants:      tenants,
		byExternalID: make(map[string]Tenant, len(tenants)),
		byDNS:        make(map[string]Tenant, 2*len(tenants)),
	}

	for _, tenant := range tenants {
		if tenant.ExternalID != "" {
			snapshot.byExternalID[strings.ToLower(tenant.ExternalID)] = tenant
		}
		if tenant.Name != "" {
			snapshot.byDNS[strings.ToLower(tenant.Name)] = tenant
		}
		if tenant.DomainName != "" {
			snapshot.byDNS[strings.ToLower(tenant.DomainName)] = tenant
		}
	}
	return snapshot
}

// Store serves the tenants of the mounted file. A reload reads the whole file and replaces the snapshot at once; a read
// or parse failure leaves the previous one in place.
type Store struct {
	path    string
	current atomic.Pointer[snapshot]
	hub     *hub
}

// NewStore returns a store holding the tenants file. The file is optional: when it cannot be read the store starts
// empty, and a later change to the mount is picked up like any other.
func NewStore() *Store {
	store := newStore(file)
	if err := store.reload(); err != nil {
		logger.Warnf("Starting with an empty tenant list, cannot load %s: %v", file, err)
	}
	return store
}

func newStore(path string) *Store {
	store := &Store{path: path}
	store.current.Store(newSnapshot(nil))
	store.hub = newHub(store)
	return store
}

// List returns every tenant, in the order the tenants file lists them. The slice is a copy: the snapshot behind it is
// shared by every request and must not be mutable from outside.
func (s *Store) List() []Tenant {
	tenants := s.current.Load().tenants
	result := make([]Tenant, len(tenants))
	copy(result, tenants)
	return result
}

// ByExternalID returns the tenant whose external id is id, ignoring case.
func (s *Store) ByExternalID(id string) (Tenant, bool) {
	tenant, found := s.current.Load().byExternalID[strings.ToLower(id)]
	return tenant, found
}

// ByDNS returns the tenant whose name, or failing that whose domain name, is name, ignoring case.
func (s *Store) ByDNS(name string) (Tenant, bool) {
	tenant, found := s.current.Load().byDNS[strings.ToLower(name)]
	return tenant, found
}

func (s *Store) reload() error {
	tenants, err := load(s.path)
	if err != nil {
		return err
	}

	previous := s.current.Load().tenants
	s.current.Store(newSnapshot(tenants))

	// Published after the swap, so a subscriber never reads an event about a snapshot older than the one it holds.
	s.hub.broadcast(diff(previous, tenants))
	return nil
}
