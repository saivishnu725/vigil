package auth

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

// MinPasswordLength is the shortest password accepted at sign-up.
const MinPasswordLength = 8

// ErrWrongPassword is returned by CheckPassword when the password does not match.
var ErrWrongPassword = errors.New("wrong password")

// HashPassword returns a bcrypt hash of password to store in the database.
// bcrypt is deliberately slow and salts every hash, which makes stolen
// hashes expensive to crack.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// CheckPassword returns nil if password matches hash, ErrWrongPassword if it
// does not, and another error if hash is not a valid bcrypt hash.
func CheckPassword(hash, password string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return ErrWrongPassword
	}
	return err
}
