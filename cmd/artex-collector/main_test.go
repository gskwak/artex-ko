package main

import (
	"path/filepath"
	"testing"

	"github.com/Autumn-27/artex/collector"
)

func TestSetCredentialUpdatesProtectedState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	state := collector.NewState("https://artex.example", "old", 7, "test")
	if err := collector.SaveState(path, state); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"credential", "--state", path, "--value", "new-secret"}); err != nil {
		t.Fatal(err)
	}
	updated, err := collector.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Credential != "new-secret" {
		t.Fatalf("credential = %q", updated.Credential)
	}
}
