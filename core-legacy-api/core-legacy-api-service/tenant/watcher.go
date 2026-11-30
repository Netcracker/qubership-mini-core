package tenant

import (
	"context"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
)

// debounceDelay is how long the watcher waits for the burst of events a single file replacement produces before it
// re-reads the file.
const debounceDelay = 200 * time.Millisecond

var watcherLogger = logging.GetLogger("TenantWatcher")

// Watch re-reads the tenants file until ctx is cancelled: when the directory holding it reports a change, and on every
// tick of interval as a fallback for changes the file system does not report.
//
// The directory is watched rather than the file because Kubernetes publishes a ConfigMap update by replacing the
// "..data" symlink inside the mount, which leaves a watch on the file's own inode pointing at the old content.
func (s *Store) Watch(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultReloadInterval
	}

	var events <-chan fsnotify.Event
	var failures <-chan error

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		watcherLogger.Errorf("Cannot watch tenants directory, relying on the %s re-read only: %v", interval, err)
	} else {
		defer watcher.Close()
		if err := watcher.Add(filepath.Dir(s.path)); err != nil {
			watcherLogger.Errorf("Cannot watch %s, relying on the %s re-read only: %v", filepath.Dir(s.path), interval, err)
		} else {
			events = watcher.Events
			failures = watcher.Errors
		}
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	debounce := time.NewTimer(interval)
	if !debounce.Stop() {
		<-debounce.C
	}
	defer debounce.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			resetTimer(debounce, debounceDelay)
		case eventErr, ok := <-failures:
			if !ok {
				failures = nil
				continue
			}
			watcherLogger.Warnf("Tenants directory watcher reported an error: %v", eventErr)
		case <-debounce.C:
			s.reloadAndLog(ctx, "change in the tenants directory")
		case <-ticker.C:
			s.reloadAndLog(ctx, "periodic re-read")
		}
	}
}

func (s *Store) reloadAndLog(ctx context.Context, reason string) {
	replaced, err := s.Reload()
	if err != nil {
		watcherLogger.Warnf("Keeping the previous tenant snapshot, %s failed: %v", reason, err)
		return
	}
	if replaced {
		watcherLogger.InfoC(ctx, "Tenant snapshot reloaded after %s: %d tenants", reason, len(s.Snapshot().List()))
	}
}

func resetTimer(timer *time.Timer, delay time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(delay)
}
