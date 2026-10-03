// Package auth holds the security helpers: random tokens and passwords.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

// NewToken returns a random, URL-safe secret: 32 random bytes as hex.
// It is used for region keys, join codes, session cookies and reset links.
func NewToken() string {
	b := make([]byte, 32)
	rand.Read(b) // never returns an error (see the crypto/rand docs)
	return hex.EncodeToString(b)
}

// HashToken returns the SHA-256 of token as hex. Only the hash is stored in
// the database, so a leaked database does not leak working secrets. A fast
// hash is fine here because tokens are long and random, unlike passwords.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
