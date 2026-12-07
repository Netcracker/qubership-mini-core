package store

import (
	"strings"
	"sync/atomic"

	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
)

// Store serves the tenants of the mounted file. Reload reads the whole file and replaces the tenant list at once; a read
// or parse failure leaves the previous list in place.
type Store struct {
	current atomic.Pointer[[]model.Tenant]
}

// New returns an empty store.
func New() *Store {
	store := &Store{}
	empty := []model.Tenant{}
	store.current.Store(&empty)
	return store
}

// Reload replaces the served tenants with next.
func (s *Store) Reload(next []model.Tenant) {
	tenants := make([]model.Tenant, len(next))
	copy(tenants, next)
	s.current.Store(&tenants)
}

// List returns every tenant, in the order the tenants file lists them. The slice is a copy: the list behind it is shared
// by every request and must not be mutable from outside.
func (s *Store) List() []model.Tenant {
	tenants := *s.current.Load()
	result := make([]model.Tenant, len(tenants))
	copy(result, tenants)
	return result
}

// ByExternalID returns the tenant whose external id is id, ignoring case. A repeated id answers with its last entry,
// which is how the file defines a duplicate everywhere else in this API.
func (s *Store) ByExternalID(id string) (model.Tenant, bool) {
	return findLast(*s.current.Load(), func(tenant model.Tenant) bool {
		return strings.EqualFold(tenant.ExternalID, id)
	})
}

// ByDNS returns the tenant whose name equals the value, or, failing that, whose domain name does, ignoring case. A
// repeated value answers with its last entry.
func (s *Store) ByDNS(value string) (model.Tenant, bool) {
	tenants := *s.current.Load()

	if tenant, found := findLast(tenants, func(tenant model.Tenant) bool {
		return strings.EqualFold(tenant.Name, value)
	}); found {
		return tenant, true
	}

	return findLast(tenants, func(tenant model.Tenant) bool {
		return tenant.DomainName != "" && strings.EqualFold(tenant.DomainName, value)
	})
}

func findLast(tenants []model.Tenant, matches func(model.Tenant) bool) (model.Tenant, bool) {
	var found model.Tenant
	var matched bool

	for _, tenant := range tenants {
		if matches(tenant) {
			found, matched = tenant, true
		}
	}
	return found, matched
}
