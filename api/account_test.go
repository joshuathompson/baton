package api

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

// Goal: writeFileAtomic must leave exactly the written bytes at the target
// path, at the same permissions the old ioutil.WriteFile left, with the
// temp file consumed, and must propagate filesystem errors instead of
// silently succeeding. This pins the contract that makes concurrent baton
// processes safe: the config on disk is always one complete document.
func TestWriteFileAtomic(t *testing.T) {
	dir, err := ioutil.TempDir("", "writefileatomic")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "baton.json")

	// A shorter write after a longer one is the corruption case: the old
	// truncate+write could leave the longer write's tail past the end.
	contents := [][]byte{
		[]byte(`{"access_token":"0123456789abcdefghijklmnopqrstuvwxyz","expires_in":3600}`),
		[]byte(`{"access_token":"short"}`),
	}
	for _, data := range contents {
		if err := writeFileAtomic(path, data); err != nil {
			t.Fatalf("writeFileAtomic(%s) errored: %v", data, err)
		}

		got, err := ioutil.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(data) {
			t.Fatalf("config on disk = %q, want exactly %q", got, data)
		}
	}

	stat, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := stat.Mode().Perm(); perm != 0644 {
		t.Errorf("config perm = %o, want 644", perm)
	}

	// Negative space: rename must consume the temp file, so the directory
	// holds only the config. A leftover baton.json.tmp* entry means the
	// rename never happened.
	entries, err := ioutil.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("%d entries in config dir, want exactly 1 (the config)", len(entries))
	}
}

func TestWriteFileAtomicErrorPropagated(t *testing.T) {
	missingDir := filepath.Join(os.TempDir(), "writefileatomic-no-such-dir")
	badPath := filepath.Join(missingDir, "baton.json")

	err := writeFileAtomic(badPath, []byte("{}"))
	if err == nil {
		t.Fatal("writeFileAtomic into a nonexistent dir returned nil error, want the TempFile failure")
	}
}
