package vault

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"strings"
	"sync"
	"testing"
)

var (
	keysOnce   sync.Once
	keyA, keyB *rsa.PrivateKey
)

func twoKeys(t *testing.T) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	keysOnce.Do(func() {
		var err error
		if keyA, err = rsa.GenerateKey(rand.Reader, MinWorkerKeyBits); err != nil {
			panic(err)
		}
		if keyB, err = rsa.GenerateKey(rand.Reader, MinWorkerKeyBits); err != nil {
			panic(err)
		}
	})
	return keyA, keyB
}

func TestAReplyOpensOnlyWithItsJobKeyAndRun(t *testing.T) {
	a, b := twoKeys(t)
	pubText, err := MarshalWorkerKey(&a.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ParseWorkerKey(pubText)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"values":{"GP100_PASSWORD":{"value":"Zebra#Secret-4471","secret":true}}}`)
	s, err := SealReply(pub, body, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if s.Alg != ReplyAlg || strings.Contains(s.Data+s.Key+s.Nonce, "Zebra") {
		t.Fatalf("sealed reply: %+v", s)
	}

	got, err := OpenReply(a, s, "run-1")
	if err != nil || string(got) != string(body) {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := OpenReply(b, s, "run-1"); err == nil {
		t.Fatal("another job's key opened the reply")
	}
	if _, err := OpenReply(a, s, "run-2"); err == nil {
		t.Fatal("the reply opened as the reply of another run")
	}
	tampered := *s
	raw, _ := base64.StdEncoding.DecodeString(s.Data)
	raw[0] ^= 1
	tampered.Data = base64.StdEncoding.EncodeToString(raw)
	if _, err := OpenReply(a, &tampered, "run-1"); err == nil {
		t.Fatal("a changed reply opened")
	}
}

func TestEverySealUsesANewKeyAndNonce(t *testing.T) {
	a, _ := twoKeys(t)
	s1, _ := SealReply(&a.PublicKey, []byte("same"), "r")
	s2, _ := SealReply(&a.PublicKey, []byte("same"), "r")
	if s1.Key == s2.Key || s1.Nonce == s2.Nonce || s1.Data == s2.Data {
		t.Fatal("two seals of the same reply look alike")
	}
}

func TestOnlyAnRSAKeyOf3072BitsOrMoreIsAccepted(t *testing.T) {
	if _, err := ParseWorkerKey("  "); err != ErrNoWorkerKey {
		t.Fatalf("empty key: %v", err)
	}
	for name, text := range map[string]string{
		"not base64": "%%%",
		"not a key":  base64.StdEncoding.EncodeToString([]byte("hello")),
		"rsa 2048":   mustMarshal(t, rsaPub(t, 2048)),
		"ec p-256":   ecKey(t),
	} {
		if _, err := ParseWorkerKey(text); err != ErrBadWorkerKey {
			t.Errorf("%s: %v", name, err)
		}
	}
	a, _ := twoKeys(t)
	if _, err := ParseWorkerKey(mustMarshal(t, &a.PublicKey)); err != nil {
		t.Fatalf("rsa 3072: %v", err)
	}
}

func rsaPub(t *testing.T, bits int) *rsa.PublicKey {
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return &k.PublicKey
}

func mustMarshal(t *testing.T, pub *rsa.PublicKey) string {
	s, err := MarshalWorkerKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ecKey(t *testing.T) string {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}
