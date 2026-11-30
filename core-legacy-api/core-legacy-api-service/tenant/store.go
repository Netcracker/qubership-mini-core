package tenant

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// Snapshot is an immutable view of the served tenants. Lookups are map reads, so a request can take the snapshot once and
// use it for the whole request without locking.
type Snapshot struct {
	tenants      []Tenant
	byExternalID map[string]Tenant
	byDNS        map[string]Tenant
}

func newSnapshot(tenants []Tenant) *Snapshot {
	snapshot := &Snapshot{
		tenants:      make([]Tenant, len(tenants)),
		byExternalID: make(map[string]Tenant, len(tenants)),
		byDNS:        make(map[string]Tenant, 2*len(tenants)),
	}
	copy(snapshot.tenants, tenants)

	for _, tenant := range tenants {
		if tenant.ExternalID != nil {
			snapshot.byExternalID[externalIDKey(*tenant.ExternalID)] = tenant
		}
		snapshot.byDNS[strings.ToLower(tenant.Name)] = tenant
		if tenant.DomainName != nil && *tenant.DomainName != "" {
			snapshot.byDNS[strings.ToLower(*tenant.DomainName)] = tenant
		}
	}
	return snapshot
}

// List returns every tenant, in the order the tenants file lists them.
func (s *Snapshot) List() []Tenant {
	tenants := make([]Tenant, len(s.tenants))
	copy(tenants, s.tenants)
	return tenants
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

// Store publishes the tenants file as an atomic snapshot. A read or parse failure never replaces the published snapshot,
// so an unreadable file leaves the service serving what it loaded last.
type Store struct {
	path string

	current atomic.Pointer[Snapshot]
	loadMu  sync.Mutex
	lastSum [sha256.Size]byte
	loaded  bool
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

// Reload reads the tenants file and publishes a new snapshot when the content differs from the last successful load. It
// reports whether a snapshot was published. An error means the file could not be read or parsed and the previously
// published snapshot is still in place.
func (s *Store) Reload() (bool, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return false, err
	}
	return s.load(data)
}

func (s *Store) load(data []byte) (bool, error) {
	sum := sha256.Sum256(data)

	s.loadMu.Lock()
	defer s.loadMu.Unlock()

	if s.loaded && s.lastSum == sum {
		return false, nil
	}

	tenants, err := parse(data)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", s.path, err)
	}

	s.current.Store(newSnapshot(tenants))
	s.lastSum = sum
	s.loaded = true
	return true, nil
}
