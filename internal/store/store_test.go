package store

import (
	"path/filepath"
	"testing"
)

// openTest opens a fresh database in a temporary directory.
func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// newOrg creates an org for a test and returns its ID.
func newOrg(t *testing.T, s *Store) int64 {
	t.Helper()
	id, err := s.CreateOrg(t.Context(), "Test org")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOpenTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for range 2 { // the second Open must skip migrations that already ran
		s, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
}

func TestOrg(t *testing.T) {
	s := openTest(t)
	id := newOrg(t, s)

	org, err := s.Org(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if org.Name != "Test org" {
		t.Errorf("Name = %q, want %q", org.Name, "Test org")
	}
	if _, err := s.Org(t.Context(), 999); err != ErrNotFound {
		t.Errorf("missing org: err = %v, want ErrNotFound", err)
	}
}
