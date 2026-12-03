package tenant

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const watchedTenant = `[{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "first"}]`

func TestWatchPicksUpFileChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	require.NoError(t, os.WriteFile(path, []byte(watchedTenant), 0o600))

	store := newStore(path)
	require.NoError(t, store.reload())

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		store.Watch(ctx)
	}()

	// The watcher registers the directory in its own goroutine, so the write is repeated until one lands after that.
	require.Eventually(t, func() bool {
		require.NoError(t, os.WriteFile(path,
			[]byte(`[{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "second"}]`), 0o600))

		tenant, found := store.ByDNS("second")
		return found && tenant.Name == "second"
	}, 2*time.Second, 20*time.Millisecond, "the watcher reloaded the file")

	cancel()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Watch did not return after the context was cancelled")
	}
}

func TestWatchKeepsSnapshotOnBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tenants.json")
	require.NoError(t, os.WriteFile(path, []byte(watchedTenant), 0o600))

	store := newStore(path)
	require.NoError(t, store.reload())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go store.Watch(ctx)

	time.Sleep(100 * time.Millisecond) // let the watcher register the directory before the file changes
	require.NoError(t, os.WriteFile(path, []byte(`not json`), 0o600))
	time.Sleep(100 * time.Millisecond)

	_, found := store.ByDNS("first")
	assert.True(t, found, "the last good snapshot is still served")
}

func TestWatchStopsWhenDirectoryCannotBeWatched(t *testing.T) {
	store := newStore(filepath.Join(t.TempDir(), "absent-dir", "tenants.json"))

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		store.Watch(context.Background())
	}()

	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Watch did not return when the directory cannot be watched")
	}
}
