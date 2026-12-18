package store

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
)

const scratch = constants.DirTemp + "/" + constants.DirSBOM

// Open prepares the volume's folders and empties the temporary one: a killed scan leaves image layers there.
func Open(dir string) (*Store, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, failed(dir, constants.ActionOpen, err)
	}
	err = root.RemoveAll(constants.DirTemp)
	for _, name := range []string{constants.DirSBOM, constants.DirReport, constants.DirCache, constants.DirTemp} {
		err = errors.Join(err, root.MkdirAll(name, constants.DirMode))
	}
	if err != nil {
		_ = root.Close()
		return nil, failed(dir, constants.ActionPrepare, err)
	}
	return &Store{root: root, dir: dir}, nil
}

func (s *Store) CacheDir() string { return filepath.Join(s.dir, constants.DirCache) }

func (s *Store) TempDir() string { return filepath.Join(s.dir, constants.DirTemp) }

func (s *Store) HasSBOM(digest string) bool {
	file, err := fileName(constants.DirSBOM, digest)
	if err != nil {
		return false
	}
	_, err = s.root.Stat(file)
	return err == nil
}

// ScratchSBOM is the one uncompressed SBOM on the volume: Trivy writes it for SaveSBOM and reads what ExtractSBOM left.
func (s *Store) ScratchSBOM() string { return filepath.Join(s.dir, scratch) }

func (s *Store) DropScratch() { _ = s.root.Remove(scratch) }

func (s *Store) SaveSBOM(digest string) error {
	return s.save(constants.DirSBOM, digest, func(w io.Writer) error {
		in, err := s.root.Open(scratch)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		_, err = io.Copy(w, in)
		return err
	})
}

func (s *Store) ExtractSBOM(digest string) error {
	return s.load(constants.DirSBOM, digest, func(r io.Reader) error {
		out, err := s.root.OpenFile(scratch, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, constants.FileMode)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(r, constants.MaxSBOMBytes))
		return errors.Join(err, out.Close())
	})
}

func (s *Store) SaveReport(report *imagedata.ScanReport) error {
	return s.save(constants.DirReport, report.Digest, func(w io.Writer) error { return json.NewEncoder(w).Encode(report) })
}

// Report answers nil for a version without one.
func (s *Store) Report(digest string) (*imagedata.ScanReport, error) {
	var report imagedata.ScanReport
	err := s.load(constants.DirReport, digest, func(r io.Reader) error { return json.NewDecoder(r).Decode(&report) })
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &report, nil
}

// Digests lists the versions with a stored SBOM.
func (s *Store) Digests() ([]string, error) {
	entries, err := fs.ReadDir(s.root.FS(), constants.DirSBOM)
	if err != nil {
		return nil, failed(constants.DirSBOM, constants.ActionList, err)
	}
	digests := make([]string, constants.DefaultInitValue, len(entries))
	for _, entry := range entries {
		hex, ok := strings.CutSuffix(entry.Name(), constants.FileSuffix)
		if digest := imagedata.DigestPrefix + hex; ok && imagedata.ValidDigest(digest) {
			digests = append(digests, digest)
		}
	}
	return digests, nil
}

func (s *Store) Remove(digest string) error {
	var all error
	for _, dir := range []string{constants.DirSBOM, constants.DirReport} {
		name, err := fileName(dir, digest)
		if err != nil {
			return err
		}
		if err := s.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			all = errors.Join(all, failed(name, constants.ActionRemove, err))
		}
	}
	return all
}

// Begin counts the attempts at one version that never ended: the kernel stops the whole container when a scan takes
// more memory than it has.
func (s *Store) Begin(digest string) (int, error) {
	attempt := Attempt{}
	if raw, err := s.root.ReadFile(constants.AttemptFile); err == nil {
		// A file cut short by that stop reads as no attempt.
		_ = json.Unmarshal(raw, &attempt)
	}
	if attempt.Digest != digest {
		attempt = Attempt{Digest: digest}
	}
	ended := attempt.Count
	attempt.Count++
	raw, _ := json.Marshal(attempt)
	if err := s.root.WriteFile(constants.AttemptFile, raw, constants.FileMode); err != nil {
		return ended, failed(constants.AttemptFile, constants.ActionWrite, err)
	}
	return ended, nil
}

func (s *Store) End() {
	_ = s.root.Remove(constants.AttemptFile)
}

// save writes beside the file and renames, so a stop never leaves half a file under the real name.
func (s *Store) save(dir, digest string, write func(io.Writer) error) error {
	name, err := fileName(dir, digest)
	if err != nil {
		return err
	}
	part := name + constants.PartSuffix
	file, err := s.root.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, constants.FileMode)
	if err != nil {
		return failed(name, constants.ActionWrite, err)
	}
	zip := gzip.NewWriter(file)
	if err := errors.Join(write(zip), zip.Close(), file.Close()); err != nil {
		_ = s.root.Remove(part)
		return failed(name, constants.ActionWrite, err)
	}
	if err := s.root.Rename(part, name); err != nil {
		return failed(name, constants.ActionWrite, err)
	}
	return nil
}

func (s *Store) load(dir, digest string, read func(io.Reader) error) error {
	name, err := fileName(dir, digest)
	if err != nil {
		return err
	}
	file, err := s.root.Open(name)
	if err != nil {
		return failed(name, constants.ActionRead, err)
	}
	defer func() { _ = file.Close() }()
	zip, err := gzip.NewReader(file)
	if err != nil {
		return failed(name, constants.ActionRead, err)
	}
	if err := read(zip); err != nil {
		return failed(name, constants.ActionRead, err)
	}
	return nil
}

func fileName(dir, digest string) (string, error) {
	if !imagedata.ValidDigest(digest) {
		return constants.EmptyString, fmt.Errorf(string(constants.ErrStoreDigest), digest)
	}
	return filepath.Join(dir, strings.TrimPrefix(digest, imagedata.DigestPrefix)+constants.FileSuffix), nil
}

func failed(name, action string, err error) error {
	return fmt.Errorf(string(constants.ErrStore), action, name, err)
}
