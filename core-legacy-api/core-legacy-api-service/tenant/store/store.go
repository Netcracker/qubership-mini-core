package store

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync/atomic"

	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
)

// logger is the package's only logger.
var logger = logging.GetLogger("tenant-store")

// Snapshots is where the store takes its tenants from: the file it serves, read once and then followed. An error that
// reports fs.ErrNotExist means the tenants are simply not configured, which is not a failure; any other error is.
type Snapshots interface {
	Load() ([]*model.Tenant, error)
	Start(ctx context.Context, receive func([]*model.Tenant)) error
}

// Store serves the tenant list. Update replaces the whole list at once, so a reader always sees one complete list and
// never a mix of two. Tenants are immutable: the store shares the values it was given instead of copying them, and
// callers treat what they get as read-only.
type Store struct {
	snapshots Snapshots

	current atomic.Pointer[[]*model.Tenant]

	// subscriber is the one function told about every new list. Subscribe sets it once, before Start; after that it is
	// only read on the goroutine Start creates.
	subscriber func([]*model.Tenant)
}

// New returns an empty store reading its tenants from snapshots.
func New(snapshots Snapshots) *Store {
	store := &Store{snapshots: snapshots}
	empty := []*model.Tenant{}
	store.current.Store(&empty)
	return store
}

// Subscribe names the function that receives every new list. Call it before Start: Update runs on the goroutine Start
// creates, so this write is ordered before every read of it.
func (s *Store) Subscribe(subscriber func([]*model.Tenant)) {
	s.subscriber = subscriber
}

// Start reads the tenants and follows the file, replacing the list and telling the subscriber about every snapshot. The
// first list is in place before Start returns, so nothing has to wait for the file to be read later.
//
// A tenants file that is not there is a normal deployment: the store starts empty and says so at info level. Any other
// read failure, and a file that cannot be followed, is a real problem and is logged as an error; the store keeps serving
// whatever it last read.
func (s *Store) Start(ctx context.Context) {
	initial, err := s.snapshots.Load()
	switch {
	case missing(err):
		logger.Info("The tenants file is not mounted, starting with no tenants")
		initial = nil
	case err != nil:
		logger.Errorf("Cannot read the tenants file, starting with no tenants: %v", err)
		initial = nil
	}
	s.Update(initial)

	if err := s.snapshots.Start(ctx, s.Update); err != nil {
		if missing(err) {
			logger.Info("The tenants directory is not mounted, changes are not followed")
			return
		}
		logger.Errorf("Cannot follow the tenants file, changes are picked up only on restart: %v", err)
	}
}

// missing reports whether err only says the tenants file is not there, which is the normal state of a deployment that
// does not mount the ConfigMap. Anything else, a permission problem for instance, is a real failure.
func missing(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

// Update takes a new snapshot: it replaces the served tenants and hands the same list to the subscriber.
func (s *Store) Update(next []*model.Tenant) {
	tenants := make([]*model.Tenant, len(next))
	copy(tenants, next)
	s.current.Store(&tenants)

	if s.subscriber != nil {
		s.subscriber(tenants)
	}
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
