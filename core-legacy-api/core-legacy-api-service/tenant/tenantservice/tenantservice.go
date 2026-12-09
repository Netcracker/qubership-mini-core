package tenantservice

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync/atomic"

	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/utils"
)

// logger is the package's only logger.
var logger = logging.GetLogger("tenant-store")

// Repository is where the store takes its tenants from: the file it serves, read once and then followed. An error that
// reports fs.ErrNotExist means the tenants are simply not configured, which is not a failure; any other error is.
type Repository interface {
	Load() ([]*model.Tenant, error)
	Start(ctx context.Context, receive func([]*model.Tenant)) error
}

// Store serves the tenant list. Update replaces the whole list at once, so a reader always sees one complete list and
// never a mix of two. Tenants are immutable: the store shares the values it was given instead of copying them, and
// callers treat what they get as read-only.
type Store struct {
	repository Repository

	current atomic.Pointer[[]*model.Tenant]

	// subscriber is the one function told about every new list. Subscribe sets it once, before Start; after that it is
	// only read on the goroutine Start creates.
	subscriber func([]*model.Tenant)
}

// New returns an empty store reading its tenants from snapshots.
func New(snapshots Repository) *Store {
	store := &Store{
		repository: snapshots,
		subscriber: func(tenants []*model.Tenant) {},
	}
	store.current.Store(new([]*model.Tenant))
	return store
}

// Subscribe names the function that receives every new list. Call it before Start: update runs on the goroutine Start
// creates, so this write is ordered before every read of it.
func (s *Store) Subscribe(subscriber func([]*model.Tenant)) {
	s.subscriber = subscriber
}

// Start reads the tenants and follows the file, replacing the list and telling the subscriber about every snapshot. The
// first list is in place before Start returns, so nothing has to wait for the file to be read later.
//
// A tenants file that is not there is a normal deployment: the store starts empty and says so. Any other failure is
// returned, so the caller can stop the process instead of serving a tenant list the file contradicts.
func (s *Store) Start(ctx context.Context) error {
	initial, err := s.repository.Load()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cannot read the tenants file: %w", err)
		}
		initial = []*model.Tenant{}
	}
	s.update(initial)

	if err = s.repository.Start(ctx, s.update); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("cannot follow the tenants file: %w", err)
	}
	return nil
}

// Update takes a new snapshot: it replaces the served tenants and hands the same list to the subscriber.
func (s *Store) update(next []*model.Tenant) {
	snapshot := make([]*model.Tenant, len(next))
	copy(snapshot, next)
	s.current.Store(&snapshot)
	s.subscriber(snapshot)
}

// List returns every tenant, in the order the tenants file lists them. The slice is a copy, so a caller may reorder or
// replace its entries; the tenants it points at are shared and must stay read-only.
func (s *Store) List() []*model.Tenant {
	current := *s.current.Load()
	list := make([]*model.Tenant, len(current))
	copy(list, current)
	return list
}

// ByExternalID returns the tenant whose external id is id, ignoring case.
func (s *Store) ByExternalID(id string) (*model.Tenant, bool) {
	return utils.Find(*s.current.Load(), func(tenant *model.Tenant) bool {
		return strings.EqualFold(tenant.ExternalID, id)
	})
}

// ByDNS returns the tenant whose name equals the value, or, failing that, whose domain name does, ignoring case.
func (s *Store) ByDNS(value string) (*model.Tenant, bool) {
	tenants := *s.current.Load()
	tenant, ok := utils.Find(tenants, func(tenant *model.Tenant) bool {
		return strings.EqualFold(tenant.Name, value)
	})
	if !ok {
		tenant, ok = utils.Find(tenants, func(tenant *model.Tenant) bool {
			return tenant.DomainName != "" && strings.EqualFold(tenant.DomainName, value)
		})
	}
	return tenant, ok
}
