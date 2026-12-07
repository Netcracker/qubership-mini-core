package store

import (
	"strings"
	"sync/atomic"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
)

// Store serves the tenants of the mounted file. Reload replaces the whole list at once, so a reader always sees one
// complete list and never a mix of two. Tenants are immutable: the store shares the values it was given instead of
// copying them, and callers treat what they get as read-only.
type Store struct {
	current atomic.Pointer[[]*model.Tenant]
}

// New returns an empty store.
func New() *Store {
	store := &Store{}
	empty := []*model.Tenant{}
	store.current.Store(&empty)
	return store
}

// Reload replaces the served tenants with next.
func (s *Store) Reload(next []*model.Tenant) {
	tenants := make([]*model.Tenant, len(next))
	copy(tenants, next)
	s.current.Store(&tenants)
}

// List returns every tenant, in the order the tenants file lists them. The slice is a copy, so a caller may reorder or
// replace its entries; the tenants it points at are shared and must stay read-only.
func (s *Store) List() []*model.Tenant {
	tenants := *s.current.Load()
	result := make([]*model.Tenant, len(tenants))
	copy(result, tenants)
	return result
}

// ByExternalID returns the tenant whose external id is id, ignoring case. A repeated id answers with its last entry,
// which is how the file defines a duplicate everywhere else in this API.
func (s *Store) ByExternalID(id string) (*model.Tenant, bool) {
	return findLast(*s.current.Load(), func(tenant *model.Tenant) bool {
		return strings.EqualFold(tenant.ExternalID, id)
	})
}

// ByDNS returns the tenant whose name equals the value, or, failing that, whose domain name does, ignoring case. A
// repeated value answers with its last entry.
func (s *Store) ByDNS(value string) (*model.Tenant, bool) {
	tenants := *s.current.Load()

	if tenant, found := findLast(tenants, func(tenant *model.Tenant) bool {
		return strings.EqualFold(tenant.Name, value)
	}); found {
		return tenant, true
	}

	return findLast(tenants, func(tenant *model.Tenant) bool {
		return tenant.DomainName != "" && strings.EqualFold(tenant.DomainName, value)
	})
}

func findLast(tenants []*model.Tenant, matches func(*model.Tenant) bool) (*model.Tenant, bool) {
	var found *model.Tenant

	for _, tenant := range tenants {
		if matches(tenant) {
			found = tenant
		}
	}
	return found, found != nil
}
