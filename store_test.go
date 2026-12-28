package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/pm-vishwakarma-enrollment-benefit/internal/pmv"
)

// Trap 23: a damaged file must never open as an empty register.
func TestDamagedDataFileIsRefused(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "cut off": `{"artisans":[{"id":"A1","na`, "not json": "hello"} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened as a register", name)
		}
	}
}

func TestFailedWriteChangesNothingAndSavesSurviveRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "register.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	count := func(s *Store) (n int) { s.Read(func(r *pmv.Register) { n = len(r.Artisans) }); return }
	add := func(fail error) error {
		return s.Write(func(r *pmv.Register) error {
			if _, err := r.PutArtisan(pmv.Profile{Name: "Test"}); err != nil {
				return err
			}
			return fail
		})
	}
	if err := add(nil); err != nil {
		t.Fatal(err)
	}
	if err := add(errors.New("no")); err == nil || count(s) != 1 {
		t.Fatalf("a rejected edit stayed in memory: %d artisans", count(s))
	}
	again, err := OpenStore(path)
	if err != nil || count(again) != 1 {
		t.Fatalf("after restart: %d artisans, %v", count(again), err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the data file is not owner-only: %v %v", info.Mode(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := add(nil); err == nil || count(s) != 1 {
		t.Fatalf("a failed save stayed in memory: %d artisans", count(s))
	}
}

// Review: a JSON file from another program opened as an empty register, and
// the first save would have replaced it.
func TestForeignDataFileIsRefused(t *testing.T) {
	for name, content := range map[string]string{"other tool": `{"lots":[],"entries":[]}`, "trailing": `{"artisans":[]} {}`} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened as a register", name)
		}
	}
	s, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *pmv.Register) error { _, err := r.PutArtisan(pmv.Profile{Name: "Test"}); return err }); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(s.Path()); err != nil {
		t.Fatalf("the tool's own file was refused: %v", err)
	}
}
