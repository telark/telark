package store_test

import (
	"os"
	"path/filepath"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/store"
	"github.com/telark/telark/services/discovery/internal/tests/scanner/testutil"
)

const (
	none = iota
	one
	two
	three

	first, second = "a", "b"
	sbomDir       = "sbom"
	content       = "bom"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), testutil.FileMode); err != nil {
		t.Fatal(err)
	}
}

func TestStoreKeepsAnSBOM(t *testing.T) {
	s, dir := testutil.Store(t)
	digest := testutil.Digest(first)
	if s.SaveSBOM(digest) == nil || s.HasSBOM(digest) {
		t.Fatal("an SBOM nobody wrote was kept")
	}
	write(t, s.ScratchSBOM(), content)
	if err := s.SaveSBOM(digest); err != nil || !s.HasSBOM(digest) {
		t.Fatalf("err = %v", err)
	}
	s.DropScratch()
	if err := s.ExtractSBOM(digest); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(s.ScratchSBOM()); string(raw) != content {
		t.Fatalf("sbom = %q", raw)
	}
	write(t, filepath.Join(dir, sbomDir, "notes.txt"), "x")
	if digests, err := s.Digests(); err != nil || len(digests) != one || digests[none] != digest {
		t.Fatalf("digests = %v, err = %v", digests, err)
	}
	if err := s.Remove(digest); err != nil || s.HasSBOM(digest) {
		t.Fatalf("err = %v", err)
	}
}

func TestStoreKeepsAReport(t *testing.T) {
	s, dir := testutil.Store(t)
	digest := testutil.Digest(second)
	if got, err := s.Report(digest); got != nil || err != nil {
		t.Fatalf("report = %v, err = %v", got, err)
	}
	if err := s.SaveReport(&imagedata.ScanReport{Digest: digest, Findings: []imagedata.ScanFinding{{ID: "CVE-1"}}}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Report(digest); err != nil || got.Findings[none].ID != "CVE-1" {
		t.Fatalf("report = %v, err = %v", got, err)
	}
	for _, text := range []string{"not gzip", "\x1f\x8b\x08\x00\x00\x00\x00\x00"} {
		write(t, filepath.Join(dir, "report", digest[len(imagedata.DigestPrefix):]+".json.gz"), text)
		if _, err := s.Report(digest); err == nil {
			t.Fatalf("%q was read", text)
		}
	}
}

func TestStoreRefusesOtherNames(t *testing.T) {
	s, _ := testutil.Store(t)
	bad := "sha256:../../etc/passwd"
	_, err := s.Report(bad)
	if err == nil || s.HasSBOM(bad) || s.SaveSBOM(bad) == nil || s.ExtractSBOM(bad) == nil || s.Remove(bad) == nil {
		t.Fatal("a name that is no digest was used")
	}
}

func TestAttemptsOutliveTheProcess(t *testing.T) {
	s, dir := testutil.Store(t)
	digest := testutil.Digest(first)
	for want := range three {
		if got, err := s.Begin(digest); err != nil || got != want {
			t.Fatalf("attempt = %d, err = %v, want %d", got, err, want)
		}
		var err error
		if s, err = store.Open(dir); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.Begin(testutil.Digest(second)); got != none {
		t.Fatalf("another version starts at %d", got)
	}
	s.End()
	if got, _ := s.Begin(testutil.Digest(second)); got != none {
		t.Fatalf("an ended attempt counts: %d", got)
	}
}

func TestStoreNeedsItsVolume(t *testing.T) {
	if _, err := store.Open(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Fatal("a missing volume was opened")
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, sbomDir), "a file")
	if _, err := store.Open(dir); err == nil {
		t.Fatal("a file took the folder's place")
	}
	s, dir := testutil.Store(t)
	write(t, s.ScratchSBOM(), content)
	if err := os.Mkdir(filepath.Join(dir, "attempt.json"), testutil.DirMode); err != nil {
		t.Fatal(err)
	}
	digest := testutil.Digest(first)
	hex := digest[len(imagedata.DigestPrefix):] + ".json.gz"
	if err := os.MkdirAll(filepath.Join(dir, sbomDir, hex, "full"), testutil.DirMode); err != nil {
		t.Fatal(err)
	}
	_, err := s.Begin(digest)
	if err == nil || s.SaveSBOM(digest) == nil || s.Remove(digest) == nil || s.ExtractSBOM(digest) == nil {
		t.Fatal("a folder in a file's place went unnoticed")
	}
	if err := os.RemoveAll(filepath.Join(dir, sbomDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Digests(); err == nil || s.SaveSBOM(digest) == nil {
		t.Fatal("a lost folder went unnoticed")
	}
}
