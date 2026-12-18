package security

import (
	"bytes"
	"strings"
	"testing"
)

func TestRedactLogLine(t *testing.T) {
	line := RedactLine("pairing code: ABC12345 nomor 6281234567890 token=rahasia")
	if strings.Contains(line, "6281234567890") {
		t.Fatalf("phone number leaked: %q", line)
	}
	if strings.Contains(line, "rahasia") || strings.Contains(line, "ABC12345") {
		t.Fatalf("secret leaked: %q", line)
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	plain := []byte("halo dunia")
	enc, err := EncryptData(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, plain) {
		t.Fatal("ciphertext contains plaintext")
	}
	dec, err := DecryptData(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec, plain) {
		t.Fatalf("got %q", dec)
	}
	// Tampered ciphertext must fail authentication.
	enc[len(enc)-1] ^= 0xff
	if _, err := DecryptData(key, enc); err == nil {
		t.Fatal("tampered ciphertext should not decrypt")
	}
}

func FuzzRedactLine(f *testing.F) {
	f.Add("connected 6281234567890")
	f.Add("key=abc123 token:xyz")
	f.Fuzz(func(t *testing.T, s string) {
		out := RedactLine(s)
		for _, run := range strings.Fields(out) {
			if len(run) >= 8 && isAllDigits(run) {
				t.Fatalf("digit run leaked: %q", out)
			}
		}
	})
}
func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
