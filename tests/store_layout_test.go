package tests

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ProtonMail/gluon/imap"
	"github.com/ProtonMail/gluon/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func storeLayoutLiteral(i int) []byte {
	return fmt.Appendf(nil, "From: sender@pm.me\r\nTo: user@pm.me\r\nSubject: message %v\r\n\r\nbody %v\r\n", i, i)
}

func storeLayoutShardedPath(dir string, id imap.InternalMessageID) string {
	return filepath.Join(dir, id.String()[:2], id.String())
}

func storeLayoutFlatPath(dir string, id imap.InternalMessageID) string {
	return filepath.Join(dir, id.String())
}

func storeLayoutFill(t testing.TB, st store.Store, n int) map[imap.InternalMessageID][]byte {
	messages := make(map[imap.InternalMessageID][]byte, n)

	for i := 0; i < n; i++ {
		id := imap.NewInternalMessageID()
		literal := storeLayoutLiteral(i)

		require.NoError(t, st.Set(id, bytes.NewReader(literal)))

		messages[id] = literal
	}

	return messages
}

// storeLayoutFlatten moves every message file of dir to the old flat layout and removes the emptied subfolders.
func storeLayoutFlatten(t testing.TB, dir string) {
	var paths []string

	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && filepath.Dir(path) != dir {
			paths = append(paths, path)
		}

		return nil
	}))

	for _, path := range paths {
		require.NoError(t, os.Rename(path, filepath.Join(dir, filepath.Base(path))))
	}

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	for _, entry := range entries {
		if entry.IsDir() {
			require.NoError(t, os.Remove(filepath.Join(dir, entry.Name())))
		}
	}
}

func storeLayoutRequireContent(t *testing.T, st store.Store, messages map[imap.InternalMessageID][]byte) {
	for id, literal := range messages {
		got, err := st.Get(id)
		require.NoError(t, err)
		require.Equal(t, literal, got)
	}

	ids, err := st.List()
	require.NoError(t, err)
	require.Len(t, ids, len(messages))

	for _, id := range ids {
		require.Contains(t, messages, id)
	}
}

func storeLayoutFlatCount(t testing.TB, dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return -1
	}

	count := 0

	for _, entry := range entries {
		if _, err := imap.InternalMessageIDFromString(entry.Name()); err == nil && !entry.IsDir() {
			count++
		}
	}

	return count
}

func storeLayoutWaitMigrated(t *testing.T, dir string) {
	require.Eventually(t, func() bool {
		return storeLayoutFlatCount(t, dir) == 0
	}, time.Minute, 10*time.Millisecond)
}

func storeLayoutRequireNoFile(t *testing.T, path string) {
	_, err := os.Stat(path)
	require.True(t, errors.Is(err, fs.ErrNotExist), "expected %v to be absent, got %v", path, err)
}

func TestStoreLayoutNewMessagesAreSharded(t *testing.T) {
	dir := t.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	messages := storeLayoutFill(t, st, 20)

	for id := range messages {
		require.FileExists(t, storeLayoutShardedPath(dir, id))
		storeLayoutRequireNoFile(t, storeLayoutFlatPath(dir, id))
	}

	storeLayoutRequireContent(t, st, messages)
	require.NoError(t, st.Close())
}

func TestStoreLayoutFlatStoreIsMigrated(t *testing.T) {
	dir := t.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	messages := storeLayoutFill(t, st, 50)
	require.NoError(t, st.Close())

	storeLayoutFlatten(t, dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "not-a-message"), []byte("junk"), 0o600))

	for id := range messages {
		require.FileExists(t, storeLayoutFlatPath(dir, id))
	}

	st, err = store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	storeLayoutRequireContent(t, st, messages)
	storeLayoutWaitMigrated(t, dir)

	for id := range messages {
		require.FileExists(t, storeLayoutShardedPath(dir, id))
		storeLayoutRequireNoFile(t, storeLayoutFlatPath(dir, id))
	}

	require.FileExists(t, filepath.Join(dir, "not-a-message"))

	storeLayoutRequireContent(t, st, messages)
	require.NoError(t, st.Close())
}

func TestStoreLayoutOperationsDuringMigration(t *testing.T) {
	dir := t.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	messages := storeLayoutFill(t, st, 1000)
	require.NoError(t, st.Close())

	storeLayoutFlatten(t, dir)

	st, err = store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	var deleted []imap.InternalMessageID

	for id := range messages {
		if len(deleted) == 100 {
			break
		}

		deleted = append(deleted, id)
	}

	var wg sync.WaitGroup

	wg.Add(2)

	go func() {
		defer wg.Done()

		for id, literal := range messages {
			if slices.Contains(deleted, id) {
				continue
			}

			got, err := st.Get(id)
			assert.NoError(t, err)
			assert.Equal(t, literal, got)
		}
	}()

	go func() {
		defer wg.Done()

		for _, id := range deleted {
			assert.NoError(t, st.Delete(id))
		}
	}()

	added := storeLayoutFill(t, st, 100)

	wg.Wait()

	for _, id := range deleted {
		delete(messages, id)
	}

	for id, literal := range added {
		messages[id] = literal
	}

	storeLayoutRequireContent(t, st, messages)
	storeLayoutWaitMigrated(t, dir)

	for _, id := range deleted {
		storeLayoutRequireNoFile(t, storeLayoutFlatPath(dir, id))
		storeLayoutRequireNoFile(t, storeLayoutShardedPath(dir, id))
	}

	storeLayoutRequireContent(t, st, messages)
	require.NoError(t, st.Close())
}

func TestStoreLayoutCloseStopsMigration(t *testing.T) {
	dir := t.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	messages := storeLayoutFill(t, st, 1000)
	require.NoError(t, st.Close())

	storeLayoutFlatten(t, dir)

	st, err = store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)
	require.NoError(t, st.Close())
	require.NoError(t, st.Close())

	st, err = store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	storeLayoutRequireContent(t, st, messages)
	storeLayoutWaitMigrated(t, dir)
	storeLayoutRequireContent(t, st, messages)
	require.NoError(t, st.Close())
}

func TestStoreLayoutInterruptedMigrationIsResumed(t *testing.T) {
	dir := t.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	messages := storeLayoutFill(t, st, 40)
	require.NoError(t, st.Close())

	storeLayoutFlatten(t, dir)

	moved := 0

	for id := range messages {
		if moved == len(messages)/2 {
			break
		}

		require.NoError(t, os.MkdirAll(filepath.Dir(storeLayoutShardedPath(dir, id)), 0o700))
		require.NoError(t, os.Rename(storeLayoutFlatPath(dir, id), storeLayoutShardedPath(dir, id)))

		moved++
	}

	st, err = store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	storeLayoutWaitMigrated(t, dir)

	for id := range messages {
		require.FileExists(t, storeLayoutShardedPath(dir, id))
		storeLayoutRequireNoFile(t, storeLayoutFlatPath(dir, id))
	}

	storeLayoutRequireContent(t, st, messages)
	require.NoError(t, st.Close())
}

func TestStoreLayoutHalfMigratedStore(t *testing.T) {
	dir := t.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	messages := storeLayoutFill(t, st, 40)

	var flat, sharded []imap.InternalMessageID

	for id := range messages {
		if len(flat) < len(messages)/2 {
			require.NoError(t, os.Rename(storeLayoutShardedPath(dir, id), storeLayoutFlatPath(dir, id)))
			flat = append(flat, id)
		} else {
			sharded = append(sharded, id)
		}
	}

	storeLayoutRequireContent(t, st, messages)

	require.NoError(t, st.Delete(flat[0], sharded[0]))

	for _, id := range []imap.InternalMessageID{flat[0], sharded[0]} {
		storeLayoutRequireNoFile(t, storeLayoutFlatPath(dir, id))
		storeLayoutRequireNoFile(t, storeLayoutShardedPath(dir, id))

		_, err := st.Get(id)
		require.ErrorIs(t, err, fs.ErrNotExist)

		delete(messages, id)
	}

	storeLayoutRequireContent(t, st, messages)

	require.ErrorIs(t, st.Delete(flat[0]), fs.ErrNotExist)

	require.NoError(t, st.Set(flat[1], bytes.NewReader([]byte("rewritten"))))
	messages[flat[1]] = []byte("rewritten")

	require.NoError(t, st.Close())

	st, err = store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	storeLayoutWaitMigrated(t, dir)

	for id := range messages {
		require.FileExists(t, storeLayoutShardedPath(dir, id))
		storeLayoutRequireNoFile(t, storeLayoutFlatPath(dir, id))
	}

	storeLayoutRequireContent(t, st, messages)
	require.NoError(t, st.Close())
}

func TestStoreLayoutDeleteRemovesEitherLayout(t *testing.T) {
	dir := t.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(t, err)

	messages := storeLayoutFill(t, st, 2)

	var ids []imap.InternalMessageID

	for id := range messages {
		ids = append(ids, id)
	}

	require.NoError(t, os.Rename(storeLayoutShardedPath(dir, ids[0]), storeLayoutFlatPath(dir, ids[0])))

	for _, id := range ids {
		require.NoError(t, st.Delete(id))
		storeLayoutRequireNoFile(t, storeLayoutFlatPath(dir, id))
		storeLayoutRequireNoFile(t, storeLayoutShardedPath(dir, id))
	}

	list, err := st.List()
	require.NoError(t, err)
	require.Empty(t, list)
	require.NoError(t, st.Close())
}

const storeLayoutBenchMessages = 65_000

func BenchmarkStoreLayout65K(b *testing.B) {
	dir := b.TempDir()

	st, err := store.NewOnDiskStore(dir, []byte("pass"))
	require.NoError(b, err)

	literal := make([]byte, 2048)
	rand.New(rand.NewSource(1)).Read(literal) //nolint:gosec

	ids := make([]imap.InternalMessageID, storeLayoutBenchMessages)

	for i := range ids {
		ids[i] = imap.NewInternalMessageID()
		require.NoError(b, st.Set(ids[i], bytes.NewReader(literal)))
	}

	b.Run("Set", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			require.NoError(b, st.Set(ids[i%len(ids)], bytes.NewReader(literal)))
		}
	})

	b.Run("Get", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			if _, err := st.Get(ids[(i*7919)%len(ids)]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("List", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			list, err := st.List()
			if err != nil {
				b.Fatal(err)
			}

			if len(list) != len(ids) {
				b.Fatalf("listed %v messages, want %v", len(list), len(ids))
			}
		}
	})

	require.NoError(b, st.Close())

	b.Run("OpenFlatAndList", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			b.StopTimer()
			storeLayoutFlatten(b, dir)
			b.StartTimer()

			st, err := store.NewOnDiskStore(dir, []byte("pass"))
			if err != nil {
				b.Fatal(err)
			}

			list, err := st.List()
			if err != nil {
				b.Fatal(err)
			}

			if len(list) != len(ids) {
				b.Fatalf("listed %v messages, want %v", len(list), len(ids))
			}

			require.NoError(b, st.Close())
		}
	})

	b.Run("OpenFlatUntilMoved", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			b.StopTimer()
			storeLayoutFlatten(b, dir)
			b.StartTimer()

			st, err := store.NewOnDiskStore(dir, []byte("pass"))
			if err != nil {
				b.Fatal(err)
			}

			for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
				count := storeLayoutFlatCount(b, dir)
				if count == 0 {
					break
				}

				if count == len(ids) && time.Since(start) > 10*time.Second {
					b.Skip("the store does not move flat messages")
				}
			}

			require.NoError(b, st.Close())
		}
	})

	b.Run("ReopenAndList", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			st, err := store.NewOnDiskStore(dir, []byte("pass"))
			if err != nil {
				b.Fatal(err)
			}

			if _, err := st.List(); err != nil {
				b.Fatal(err)
			}

			require.NoError(b, st.Close())
		}
	})
}
