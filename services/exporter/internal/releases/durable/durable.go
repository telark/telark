package durable

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	FileMode = 0o600
	DirMode  = 0o700

	tempSuffix = ".tmp"
	keptSuffix = ".damaged-"
	keptBytes  = 8
	noName     = ""
)

var ErrLocked = errors.New("the directory is in use by another process")

// Lock holds until the file is closed, or its process ends.
func Lock(path string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, FileMode)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.Join(ErrLocked, err, f.Close())
	}
	return f, nil
}

// WriteFile leaves either the old content or the new one after a crash. Only one writer may use a path.
func WriteFile(path string, write func(io.Writer) error) error {
	temp := filepath.Clean(path + tempSuffix)
	f, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, FileMode)
	if err != nil {
		return err
	}
	err = errors.Join(write(f), f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(temp, path)
	}
	if err != nil {
		return errors.Join(err, unlink(temp))
	}
	return SyncDir(filepath.Dir(path))
}

// WriteAt drops whatever followed offset, but only once data is written over it.
func WriteAt(f *os.File, offset int64, data []byte) error {
	if _, err := f.WriteAt(data, offset); err != nil {
		return err
	}
	return Cut(f, offset+int64(len(data)))
}

func Cut(f *os.File, size int64) error {
	if err := f.Truncate(size); err != nil {
		return err
	}
	return f.Sync()
}

// Keep gives a file a second name made of its content, under which it stays when the first one gets a new file.
func Keep(path string) (string, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return noName, err
	}
	sum := sha256.New()
	_, err = io.Copy(sum, f)
	if err = errors.Join(err, f.Close()); err != nil {
		return noName, err
	}
	kept := path + keptSuffix + hex.EncodeToString(sum.Sum(nil)[:keptBytes])
	if err := os.Link(path, kept); err != nil && !errors.Is(err, fs.ErrExist) {
		return noName, err
	}
	return filepath.Base(kept), SyncDir(filepath.Dir(path))
}

// Kept returns the size of every file below root that Keep set aside. One deleted meanwhile no longer counts.
func Kept(root string) (map[string]int64, error) {
	sizes := map[string]int64{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(d.Name(), keptSuffix) {
			return err
		}
		if info, err := d.Info(); err == nil {
			sizes[path] = info.Size()
		}
		return nil
	})
	return sizes, err
}

func Remove(path string) error {
	if err := unlink(path); err != nil {
		return err
	}
	return SyncDir(filepath.Dir(path))
}

func SyncDir(path string) error {
	d, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// MakeDir syncs every level up to root, so a file synced inside is still reachable after a crash.
func MakeDir(root, path string) error {
	if err := os.MkdirAll(path, DirMode); err != nil {
		return err
	}
	for dir := path; dir != root && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if err := SyncDir(dir); err != nil {
			return err
		}
	}
	return SyncDir(root)
}

func RemoveTemps(root string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, tempSuffix) {
			return err
		}
		return Remove(path)
	})
}

func unlink(path string) error {
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
