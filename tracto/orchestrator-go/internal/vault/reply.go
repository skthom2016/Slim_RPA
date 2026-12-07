package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// A reply that carries variable values to a worker is sealed for the job that asked for it. The
// worker makes a new RSA key pair for every job and sends the public key with its request. The
// reply is encrypted with a new AES-256-GCM key, and that key is encrypted with the job's public
// key (RSA-OAEP with SHA-256). The run id is bound to the reply as additional authenticated data,
// so a reply cannot be opened as the reply of another run.

const (
	// ReplyAlg names the sealing scheme in every sealed reply.
	ReplyAlg = "RSA-OAEP-256+A256GCM"
	// MinWorkerKeyBits is the smallest RSA key a worker may send.
	MinWorkerKeyBits = 3072
	// maxWorkerKeyBits bounds the work a request can ask for.
	maxWorkerKeyBits = 8192
)

var (
	// ErrNoWorkerKey means the request carried no public key.
	ErrNoWorkerKey = errors.New("the request has no public key")
	// ErrBadWorkerKey means the public key is not a usable RSA key.
	ErrBadWorkerKey = fmt.Errorf("the public key must be an RSA public key of at least %d bits, base64 of its DER (SubjectPublicKeyInfo) form", MinWorkerKeyBits)
)

// SealedReply is the JSON form of a sealed reply. All fields but Alg are standard base64.
type SealedReply struct {
	Alg   string `json:"alg"`
	Key   string `json:"key"`   // the AES key, encrypted with the worker's public key
	Nonce string `json:"nonce"` // the AES-GCM nonce
	Data  string `json:"data"`  // the AES-GCM ciphertext followed by its 16-byte tag
}

// ParseWorkerKey reads a worker's public key: base64 of the DER SubjectPublicKeyInfo.
func ParseWorkerKey(b64 string) (*rsa.PublicKey, error) {
	b64 = strings.TrimSpace(b64)
	if b64 == "" {
		return nil, ErrNoWorkerKey
	}
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, ErrBadWorkerKey
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, ErrBadWorkerKey
	}
	pub, ok := k.(*rsa.PublicKey)
	if !ok {
		return nil, ErrBadWorkerKey
	}
	if bits := pub.N.BitLen(); bits < MinWorkerKeyBits || bits > maxWorkerKeyBits {
		return nil, ErrBadWorkerKey
	}
	return pub, nil
}

// SealReply encrypts plain for the holder of pub, bound to aad (the run id).
func SealReply(pub *rsa.PublicKey, plain []byte, aad string) (*SealedReply, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	data := gcm.Seal(nil, nonce, plain, []byte(aad))
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, key, nil)
	clear(key)
	if err != nil {
		return nil, err
	}
	enc := base64.StdEncoding.EncodeToString
	return &SealedReply{Alg: ReplyAlg, Key: enc(wrapped), Nonce: enc(nonce), Data: enc(data)}, nil
}

// OpenReply is the worker's side of SealReply, for tests and tools written in Go.
func OpenReply(priv *rsa.PrivateKey, s *SealedReply, aad string) ([]byte, error) {
	if s == nil || s.Alg != ReplyAlg {
		return nil, errors.New("not a sealed reply")
	}
	dec := base64.StdEncoding.DecodeString
	wrapped, err1 := dec(s.Key)
	nonce, err2 := dec(s.Nonce)
	data, err3 := dec(s.Data)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, errors.New("the sealed reply is damaged")
	}
	key, err := rsa.DecryptOAEP(sha256.New(), nil, priv, wrapped, nil)
	if err != nil {
		return nil, errors.New("the sealed reply was not made for this key")
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("the sealed reply is damaged")
	}
	plain, err := gcm.Open(nil, nonce, data, []byte(aad))
	if err != nil {
		return nil, errors.New("the sealed reply cannot be opened: damaged, or made for another run")
	}
	return plain, nil
}

// MarshalWorkerKey is base64 of the DER SubjectPublicKeyInfo of pub, as a worker sends it.
func MarshalWorkerKey(pub *rsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(der), nil
}
