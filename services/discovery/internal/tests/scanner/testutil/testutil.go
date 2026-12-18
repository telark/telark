package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/store"
)

const (
	Repository = "docker.io/library/nginx"
	Private    = "registry.example.com/team/app"
	DirMode    = 0o700
	FileMode   = 0o600
	hexLength  = 64
)

type Recorder struct {
	mu    sync.Mutex
	lines []string
}

func (r *Recorder) Info(msg string) { r.add(msg) }

func (r *Recorder) Warn(msg string) { r.add(msg) }

func (r *Recorder) add(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, msg)
}

func (r *Recorder) Text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.lines, "\n")
}

// Digest is a valid digest made of one hex character.
func Digest(char string) string {
	return imagedata.DigestPrefix + strings.Repeat(char, hexLength)
}

func Store(t *testing.T) (volume *store.Store, dir string) {
	t.Helper()
	dir = t.TempDir()
	volume, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return volume, dir
}

// Script writes an executable that stands in for Trivy.
func Script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trivy")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), DirMode); err != nil {
		t.Fatal(err)
	}
	return path
}
