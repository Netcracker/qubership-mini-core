package tenant

import (
	"context"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

// Watch reloads the tenants file whenever the directory holding it reports a change, until ctx is cancelled.
//
// The directory is watched rather than the file because Kubernetes publishes a ConfigMap update by replacing the
// "..data" symlink inside the mount, which leaves a watch on the file's own inode pointing at the old content.
func (s *Store) Watch(ctx context.Context) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		logger.Errorf("Cannot watch the tenants directory, changes are picked up only on restart: %v", err)
		return
	}
	defer watcher.Close()

	if err := watcher.Add(filepath.Dir(s.path)); err != nil {
		logger.Errorf("Cannot watch %s, changes are picked up only on restart: %v", filepath.Dir(s.path), err)
		return
	}

	for {
		select {
		case <-ctx.Done():
			// Shutdown: closing the sessions makes every client retry against another replica or the restarted pod.
			s.hub.closeAll()
			return

		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			s.reloadAndLog(ctx, event.Name)

		case failure, ok := <-watcher.Errors:
			if !ok {
				return
			}
			logger.Warnf("Tenants directory watcher reported an error: %v", failure)
		}
	}
}

func (s *Store) reloadAndLog(ctx context.Context, reason string) {
	if err := s.reload(); err != nil {
		logger.Warnf("Keeping the previous tenant snapshot, reload after %s failed: %v", reason, err)
		return
	}

	logger.InfoC(ctx, "Tenant snapshot reloaded after %s: %d tenants", reason, len(s.List()))
}
