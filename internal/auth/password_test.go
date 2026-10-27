package auth

import "testing"

func TestPassword(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckPassword(hash, "correct horse"); err != nil {
		t.Errorf("right password: err = %v, want nil", err)
	}
	if err := CheckPassword(hash, "wrong horse"); err != ErrWrongPassword {
		t.Errorf("wrong password: err = %v, want ErrWrongPassword", err)
	}
}
