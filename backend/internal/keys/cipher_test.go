package keys

import (
	"bytes"
	"regexp"
	"testing"
)

func testCipher(t *testing.T) *Cipher {
	t.Helper()
	c, err := NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	c := testCipher(t)
	enc, err := c.Encrypt("ABCDE-FGHJK-LMNPQ")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, []byte("ABCDE")) {
		t.Fatal("ciphertext contains plaintext")
	}
	got, err := c.Decrypt(enc)
	if err != nil {
		t.Fatal(err)
	}
	if got != "ABCDE-FGHJK-LMNPQ" {
		t.Fatalf("got %q", got)
	}
}

func TestEncryptUsesFreshNonce(t *testing.T) {
	c := testCipher(t)
	a, _ := c.Encrypt("same")
	b, _ := c.Encrypt("same")
	if bytes.Equal(a, b) {
		t.Fatal("two encryptions of the same code are identical")
	}
}

func TestDecryptRejectsTampering(t *testing.T) {
	c := testCipher(t)
	enc, _ := c.Encrypt("ABCDE")
	enc[len(enc)-1] ^= 1
	if _, err := c.Decrypt(enc); err == nil {
		t.Fatal("tampered ciphertext decrypted")
	}
}

func TestDecryptWithWrongKeyFails(t *testing.T) {
	enc, _ := testCipher(t).Encrypt("ABCDE")
	other, _ := NewCipher(bytes.Repeat([]byte{8}, 32))
	if _, err := other.Decrypt(enc); err == nil {
		t.Fatal("decrypted with the wrong key")
	}
}

func TestGenerateCodeFormat(t *testing.T) {
	re := regexp.MustCompile(`^[A-Z2-9]{5}-[A-Z2-9]{5}-[A-Z2-9]{5}$`)
	for range 100 {
		if code := GenerateCode(3, 5); !re.MatchString(code) {
			t.Fatalf("bad code %q", code)
		}
	}
}
