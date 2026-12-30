package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
)

// logger is the package's only logger.
var logger = logging.GetLogger("tenant-watcher")

// Watcher reads the tenants file and follows it. The path is fixed when the watcher is created, so no method carries it.
type Watcher struct {
	path string
}

// entry is the on-disk shape of one tenant. It carries only what the file may define: status is not read from the file,
// so a stray "status" key there cannot make a tenant look suspended. The file's tenantId is served as the API's
// externalId for compatibility with the existing tenant-manager response contract.
type entry struct {
	TenantID  string `json:"tenantId"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
}

// UnmarshalJSON rejects the removed domainName field explicitly, so an old tenants file fails loudly instead of being
// served without it.
func (e *entry) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if _, ok := raw["domainName"]; ok {
		return fmt.Errorf("domainName is deprecated and no longer supported")
	}
	type plain entry
	return json.Unmarshal(data, (*plain)(e))
}

// document is the current tenants file shape: the tenants (each optionally with its own routes) and the common routes in
// one JSON object. The routes are read by the routes repository; the tenant watcher only needs the "tenants" field.
type document struct {
	Tenants *[]entry `json:"tenants"`
}

// New returns a watcher for the tenants file at path. It touches nothing until Load or Start is called, so it cannot
// fail.
func New(path string) *Watcher {
	return &Watcher{path: path}
}

// Load reads the tenants file and returns its entries as tenants. Entries are served as the file writes them: nothing is
// checked, filtered or reordered. The tenants are immutable once returned.
//
// A file that is not there is no tenants, not an error: for a deployment that does not mount the tenants ConfigMap that is
// a normal state. The list is empty rather than nil, so the API sends it as [], never as null. Every other error, a
// permission problem or a body that is not valid JSON, is a real one.
func (w *Watcher) Load() ([]*model.Tenant, error) {
	data, err := os.ReadFile(w.path)
	if errors.Is(err, fs.ErrNotExist) {
		return []*model.Tenant{}, nil
	}
	if err != nil {
		return nil, err
	}

	entries, err := parse(data)
	if err != nil {
		return nil, err
	}

	tenants := make([]*model.Tenant, 0, len(entries))
	for _, e := range entries {
		tenants = append(tenants, &model.Tenant{
			ExternalID: e.TenantID,
			Name:       e.Name,
			Namespace:  e.Namespace,
			Status:     model.StatusActive,
		})
	}
	return tenants, nil
}

// parse accepts both file shapes: the current object with a "tenants" array beside "routes", and the older bare tenants
// array. The old shape remains readable so an existing ConfigMap keeps working while it is migrated.
func parse(data []byte) ([]entry, error) {
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		var entries []entry
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	}

	var file document
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	if file.Tenants == nil {
		return nil, fmt.Errorf("tenants key is required")
	}
	return *file.Tenants, nil
}

// Start follows the file and calls receive with the whole tenant list on every change, until ctx is cancelled. It
// returns once the directory is being watched; an error means watching could not be set up and no change will be seen.
// An error that reports fs.ErrNotExist means the directory is not there, so no change can be followed.
//
// It reads the file once before waiting for changes, so a write that lands between the caller's own Load and the
// directory watch being ready is still seen; that first list may be identical to what the caller loaded.
//
// A file that cannot be read or parsed hands nothing over, so whatever already serves the tenants keeps serving the
// previous list.
func (w *Watcher) Start(ctx context.Context, receive func([]*model.Tenant)) error {
	follow, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}

	// The directory is watched rather than the file because Kubernetes publishes a ConfigMap update by replacing the
	// "..data" symlink inside the mount, which leaves a watch on the file's own inode pointing at the old content.
	dir := filepath.Dir(w.path)
	if err = follow.Add(dir); err != nil {
		_ = follow.Close()
		return err
	}

	go func() {
		defer func() { _ = follow.Close() }()

		w.emit(ctx, receive)

		for {
			select {
			case <-ctx.Done():
				return

			case event, ok := <-follow.Events:
				if !ok {
					return
				}
				logger.Debugf("Tenants directory changed: %s", event.Name)
				w.emit(ctx, receive)

			case failure, ok := <-follow.Errors:
				if !ok {
					return
				}
				logger.Warnf("Tenants directory watcher reported an error: %v", failure)
			}
		}
	}()

	return nil
}

// emit reads the file and hands the whole list to receive. A file that is not there hands over an empty list, as Load
// reads it: the mount no longer backs any tenant. Any other read failure is reported as an error and hands nothing over,
// so the previous list keeps being served.
func (w *Watcher) emit(ctx context.Context, receive func([]*model.Tenant)) {
	tenants, err := w.Load()
	if err != nil {
		logger.Errorf("Cannot read %s, keeping the previous tenant list: %v", w.path, err)
		return
	}

	logger.InfoC(ctx, "Tenant list reloaded: %d tenants", len(tenants))
	receive(tenants)
}
