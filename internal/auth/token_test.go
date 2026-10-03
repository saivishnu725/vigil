package auth

import "testing"

func TestNewToken(t *testing.T) {
	a, b := NewToken(), NewToken()
	if len(a) != 64 {
		t.Errorf("len = %d, want 64", len(a))
	}
	if a == b {
		t.Errorf("two tokens are equal: %s", a)
	}
}

func TestHashToken(t *testing.T) {
	if HashToken("abc") != HashToken("abc") {
		t.Error("same token gave different hashes")
	}
	if HashToken("abc") == HashToken("abd") {
		t.Error("different tokens gave the same hash")
	}
}
