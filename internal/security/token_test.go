package security

import "testing"

func TestNewTokenIsRandomAndHashMatches(t *testing.T) {
	first, firstHash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	second, _, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if len(first) != 64 {
		t.Fatalf("expected 64 hex characters, got %d", len(first))
	}
	if first == second {
		t.Fatal("two generated tokens must differ")
	}
	if HashToken(first) != firstHash {
		t.Fatal("HashToken must be stable for the same raw token")
	}
	if HashToken(first) == HashToken(second) {
		t.Fatal("different tokens must hash differently")
	}
}
