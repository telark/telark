package durable

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
)

const (
	oldText = "old"
	newText = "new"
	target  = "file"
	nowhere = "none"
	inside  = "x"
	folder  = "a"

	noList   = 0o300
	noChange = 0o500

	none = 0
	one  = 1
	two  = 2
)

var errWrite = errors.New("write failed")

func writeText(text string, err error) func(io.Writer) error {
	return func(w io.Writer) error {
		_, werr := io.WriteString(w, text)
		return errors.Join(werr, err)
	}
}

func wantText(t *testing.T, path, want string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil || string(raw) != want {
		t.Fatalf("content = %q, %v, want %q", raw, err, want)
	}
}

func wantAlone(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != one {
		t.Fatalf("entries = %v, %v, want one", entries, err)
	}
}

func TestWriteFileReplacesOrKeeps(t *testing.T) {
	path := filepath.Join(t.TempDir(), target)
	if err := durable.WriteFile(path, writeText(oldText, nil)); err != nil {
		t.Fatal(err)
	}
	if err := durable.WriteFile(path, writeText(newText, errWrite)); !errors.Is(err, errWrite) {
		t.Fatalf("err = %v, want the writer's", err)
	}
	wantText(t, path, oldText)
	if err := durable.WriteFile(path, writeText(newText, nil)); err != nil {
		t.Fatal(err)
	}
	wantText(t, path, newText)
	wantAlone(t, filepath.Dir(path))
}

func TestWriteFileReportsPathsItCannotUse(t *testing.T) {
	dir := t.TempDir()
	if err := durable.WriteFile(filepath.Join(dir, nowhere, target), writeText(newText, nil)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing folder: err = %v", err)
	}
	taken := filepath.Join(dir, target)
	if err := os.Mkdir(taken, durable.DirMode); err != nil {
		t.Fatal(err)
	}
	if err := durable.WriteFile(taken, writeText(newText, nil)); err == nil {
		t.Error("a folder was replaced by a file")
	}
	wantAlone(t, dir)
}

// The null device takes what is written, but no kernel syncs it, which stands in for a disk that fails then.
func TestWriteFileKeepsTheOldFileIfTheSyncFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), target)
	if err := durable.WriteFile(path, writeText(oldText, nil)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(os.DevNull, path+".tmp"); err != nil {
		t.Fatal(err)
	}
	if err := durable.WriteFile(path, writeText(newText, nil)); err == nil {
		t.Fatal("a write that was not synced was reported as stored")
	}
	wantText(t, path, oldText)
	wantAlone(t, filepath.Dir(path))
	if err := durable.WriteFile(path, writeText(newText, nil)); err != nil {
		t.Fatal(err)
	}
	wantText(t, path, newText)
}

func TestFolderWithoutPermission(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, folder)
	path := filepath.Join(dir, target)
	keep := func() error {
		kept, err := durable.Keep(path)
		if (kept == "") != (err != nil) {
			t.Errorf("Keep = %q, %v", kept, err)
		}
		return err
	}
	if err := errors.Join(durable.MakeDir(root, dir), durable.WriteFile(path, writeText(oldText, nil))); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, durable.DirMode); err != nil {
			t.Error(err)
		}
	})
	for name, c := range map[string]struct {
		mode fs.FileMode
		act  func() error
	}{
		"Keep":    {noChange, keep},
		"MakeDir": {noList, func() error { return durable.MakeDir(root, dir) }},
	} {
		if err := os.Chmod(dir, c.mode); err != nil {
			t.Fatal(err)
		}
		if err := c.act(); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s = %v, want no permission", name, err)
		}
		if err := os.Chmod(dir, durable.DirMode); err != nil {
			t.Fatal(err)
		}
		if err := c.act(); err != nil {
			t.Errorf("%s again = %v", name, err)
		}
		wantText(t, path, oldText)
	}
}

func TestWriteAtDropsWhatFollowed(t *testing.T) {
	path := filepath.Join(t.TempDir(), target)
	if err := os.WriteFile(path, []byte("keep, then a long tail"), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Clean(path), os.O_RDWR, durable.FileMode)
	if err != nil {
		t.Fatal(err)
	}
	if err := durable.WriteAt(f, int64(len("keep")), []byte("!")); err != nil {
		t.Fatal(err)
	}
	wantText(t, path, "keep!")
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := durable.WriteAt(f, none, []byte(newText)); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("WriteAt on a closed file: err = %v", err)
	}
	if err := durable.Cut(f, none); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("Cut on a closed file: err = %v", err)
	}
}

func TestMakeDirAnyRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, c := range []struct{ root, path string }{
		{".", "a/b/c"},
		{folder, "a/d"},
		{folder, folder},
		{"a/b", "a/e"},
	} {
		if err := durable.MakeDir(c.root, c.path); err != nil {
			t.Errorf("MakeDir(%q, %q) = %v", c.root, c.path, err)
		}
		if info, err := os.Stat(c.path); err != nil || !info.IsDir() {
			t.Errorf("%q is not a folder: %v", c.path, err)
		}
	}
	if err := os.WriteFile(target, nil, durable.FileMode); err != nil {
		t.Fatal(err)
	}
	if err := durable.MakeDir(".", filepath.Join(target, inside)); err == nil {
		t.Error("a folder was made inside a file")
	}
}

func TestRemove(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, target)
	if err := os.WriteFile(path, nil, durable.FileMode); err != nil {
		t.Fatal(err)
	}
	for range two {
		if err := durable.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(path, inside), durable.DirMode); err != nil {
		t.Fatal(err)
	}
	if err := durable.Remove(path); err == nil {
		t.Error("a full folder was removed")
	}
	if err := durable.SyncDir(filepath.Join(dir, nowhere)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("SyncDir of a missing folder = %v", err)
	}
}

func TestRemoveTempsKeepsTheRest(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, durable.DirMode); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.tmp", "sub/b.tmp", "sub/kept"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, durable.FileMode); err != nil {
			t.Fatal(err)
		}
	}
	if err := durable.RemoveTemps(dir); err != nil {
		t.Fatal(err)
	}
	wantAlone(t, dir)
	wantAlone(t, sub)
	if err := durable.RemoveTemps(filepath.Join(dir, nowhere)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("RemoveTemps of a missing folder = %v", err)
	}
}

func TestKeptFindsWhatKeepSetAside(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, folder)
	path := filepath.Join(sub, target)
	if err := os.Mkdir(sub, durable.DirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(oldText), durable.FileMode); err != nil {
		t.Fatal(err)
	}
	kept, err := durable.Keep(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := durable.WriteFile(path, writeText(newText+newText, nil)); err != nil {
		t.Fatal(err)
	}
	got, err := durable.Kept(dir)
	if err != nil || len(got) != one || got[filepath.Join(sub, kept)] != int64(len(oldText)) {
		t.Errorf("Kept = %v, %v, want only %s", got, err, kept)
	}
	if _, err := durable.Kept(filepath.Join(dir, nowhere)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Kept of a missing folder = %v", err)
	}
}

func TestLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), target)
	first, err := durable.Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := durable.Lock(path); !errors.Is(err, durable.ErrLocked) {
		t.Fatalf("second lock: err = %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := durable.Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := durable.Lock(filepath.Join(path, inside)); err == nil {
		t.Error("locked a path inside a file")
	}
}
