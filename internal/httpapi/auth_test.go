package httpapi

import "testing"

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := hashPassword("a deliberately long password with spaces and symbols !@#$%^&*()")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(hash, "a deliberately long password with spaces and symbols !@#$%^&*()") {
		t.Fatal("valid password rejected")
	}
	if verifyPassword(hash, "wrong password") {
		t.Fatal("wrong password accepted")
	}
}
func TestPasswordHashRejectsMalformedHash(t *testing.T) {
	if verifyPassword("not-a-hash", "anything") {
		t.Fatal("malformed hash accepted")
	}
}
func TestRandomTokenIsUnique(t *testing.T) {
	a, err := randomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	b, err := randomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("random tokens collided")
	}
}
