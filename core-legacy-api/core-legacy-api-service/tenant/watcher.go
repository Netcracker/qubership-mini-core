package tenant

import (
	"context"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
)

var watcherLogger = logging.GetLogger("TenantWatcher")

// Watch reloads the tenants file until ctx is cancelled: when the directory holding it reports a change, and on every
// tick of interval as a fallback for changes the file system does not report.
//
// The directory is watched rather than the file because Kubernetes publishes a ConfigMap update by replacing the
// "..data" symlink inside the mount, which leaves a watch on the file's own inode pointing at the old content.
func (s *Store) Watch(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultReloadInterval
	}

	var events <-chan fsnotify.Event

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		watcherLogger.Errorf("Cannot watch the tenants directory, relying on the %s re-read only: %v", interval, err)
	} else {
		defer watcher.Close()

		if err := watcher.Add(filepath.Dir(s.path)); err != nil {
			watcherLogger.Errorf("Cannot watch %s, relying on the %s re-read only: %v", filepath.Dir(s.path), interval, err)
		} else {
			events = watcher.Events
			go logWatcherErrors(watcher.Errors)
		}
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			s.reloadAndLog(ctx, "change in the tenants directory")
		case <-ticker.C:
			s.reloadAndLog(ctx, "periodic re-read")
		}
	}
}

func logWatcherErrors(failures <-chan error) {
	for failure := range failures {
		watcherLogger.Warnf("Tenants directory watcher reported an error: %v", failure)
	}
}

func (s *Store) reloadAndLog(ctx context.Context, reason string) {
	if err := s.Reload(); err != nil {
		watcherLogger.Warnf("Keeping the previous tenant snapshot, %s failed: %v", reason, err)
		return
	}

	watcherLogger.InfoC(ctx, "Tenant snapshot reloaded after %s: %d tenants", reason, len(s.Snapshot().List()))
}
