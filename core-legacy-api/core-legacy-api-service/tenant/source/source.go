package source

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
)

// logger is the package's only logger.
var logger = logging.GetLogger("tenant-source")

// entry is the on-disk shape of one tenant. It carries only what the file may define: status is not read from the file,
// so a stray "status" key there cannot make a tenant look suspended.
type entry struct {
	ExternalID string `json:"externalId"`
	Name       string `json:"name"`
	DomainName string `json:"domainName"`
	Namespace  string `json:"namespace"`
}

// Load reads the tenants file and returns its entries as tenants. Entries are served as the file writes them: nothing is
// checked, filtered or reordered. The tenants are immutable once returned.
func Load(path string) ([]*model.Tenant, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func parse(data []byte) ([]*model.Tenant, error) {
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}

	tenants := make([]*model.Tenant, 0, len(entries))
	for _, e := range entries {
		tenants = append(tenants, &model.Tenant{
			ExternalID: e.ExternalID,
			Name:       e.Name,
			DomainName: e.DomainName,
			Namespace:  e.Namespace,
			Status:     model.StatusActive,
		})
	}
	return tenants, nil
}

// Watch follows the tenants file and emits the whole tenant list on every change, until ctx is cancelled. It re-reads
// the file once before waiting for changes, so a write that lands between the caller's own Load and the directory
// watch being ready is still seen; that first list may be identical to what the caller loaded.
//
// A file that cannot be read or parsed emits nothing and keeps the last good list wherever it is served. The channel is
// closed when ctx is cancelled or the directory cannot be watched.
func Watch(ctx context.Context, path string) <-chan []*model.Tenant {
	updates := make(chan []*model.Tenant)

	go func() {
		defer close(updates)

		watcher, err := fsnotify.NewWatcher()
		if err != nil {
			logger.Errorf("Cannot watch the tenants directory, changes are picked up only on restart: %v", err)
			return
		}
		defer func() { _ = watcher.Close() }()

		// The directory is watched rather than the file because Kubernetes publishes a ConfigMap update by replacing
		// the "..data" symlink inside the mount, which leaves a watch on the file's own inode pointing at the old
		// content.
		dir := filepath.Dir(path)
		if err := watcher.Add(dir); err != nil {
			logger.Errorf("Cannot watch %s, changes are picked up only on restart: %v", dir, err)
			return
		}

		publish(ctx, updates, path)

		for {
			select {
			case <-ctx.Done():
				return

			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				logger.Debugf("Tenants directory changed: %s", event.Name)
				publish(ctx, updates, path)

			case failure, ok := <-watcher.Errors:
				if !ok {
					return
				}
				logger.Warnf("Tenants directory watcher reported an error: %v", failure)
			}
		}
	}()

	return updates
}

func publish(ctx context.Context, updates chan<- []*model.Tenant, path string) {
	tenants, err := Load(path)
	if err != nil {
		logger.Warnf("Keeping the previous tenant list, cannot reload %s: %v", path, err)
		return
	}

	select {
	case updates <- tenants:
		logger.InfoC(ctx, "Tenant list reloaded: %d tenants", len(tenants))
	case <-ctx.Done():
	}
}
