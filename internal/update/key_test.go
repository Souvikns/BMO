package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"testing"
)

func TestDecodeKey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeKey(base64.StdEncoding.EncodeToString(pub) + "\n"); err != nil || !pub.Equal(got) {
		t.Errorf("decodeKey(good) = %v, %v", got, err)
	}
	if _, err := decodeKey("  \n"); !errors.Is(err, ErrNoKey) {
		t.Errorf("decodeKey(empty) err = %v, want ErrNoKey", err)
	}
	for _, bad := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := decodeKey(bad); err == nil || errors.Is(err, ErrNoKey) {
			t.Errorf("decodeKey(%q) err = %v", bad, err)
		}
	}
}
