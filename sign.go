package main

// sign.go — the maths behind a digital signature, in plain steps.
// 1. Hash the file with SHA-256. The hash is the file's fingerprint.
// 2. Sign that hash with a private key (ECDSA P-256). Only the key owner can do this.
// 3. Anyone can verify with the matching public key.
// A signature does NOT hide the file. It proves who signed and that the
// file has not changed since. Change one letter and the check fails.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
)

// HashFile returns the SHA-256 fingerprint of a file as hex text.
func HashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// HashBytes is the SHA-256 fingerprint of bytes already in memory
// (a file uploaded through the web UI). Same maths as HashFile.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashText is the same idea for a short string, used in tests.
func HashText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// MakeKeys creates a new private + public key pair and saves them as PEM files.
// The private key is secret. Never share it, never put it on the chain.
// It makes the keys/ folder first, because a fresh clone has no folders
// in it — Git does not save empty folders.
func MakeKeys(name string) error {
	if err := os.MkdirAll("keys", 0755); err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	privBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: privBytes})
	if err := os.WriteFile(filepath.Join("keys", name+".pem"), privPEM, 0600); err != nil {
		return err
	}
	pubBytes, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return err
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubBytes})
	return os.WriteFile(filepath.Join("keys", name+".pub.pem"), pubPEM, 0644)
}

// LoadPrivateKey reads a private key back from keys/<name>.pem.
func LoadPrivateKey(name string) (*ecdsa.PrivateKey, error) {
	data, err := os.ReadFile(filepath.Join("keys", name+".pem"))
	if err != nil {
		return nil, fmt.Errorf("no key for %s — run: go run . keys", name)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("bad private key file")
	}
	return x509.ParseECPrivateKey(block.Bytes)
}

// LoadPublicKey reads a public key back from keys/<name>.pub.pem.
func LoadPublicKey(name string) (*ecdsa.PublicKey, error) {
	data, err := os.ReadFile(filepath.Join("keys", name+".pub.pem"))
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("bad public key file")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("not an ECDSA public key")
	}
	return key, nil
}

// SignHash signs a hex hash with a private key. It returns r and s as hex.
func SignHash(priv *ecdsa.PrivateKey, hashHex string) (string, string, error) {
	hash, err := hex.DecodeString(hashHex)
	if err != nil {
		return "", "", err
	}
	r, s, err := ecdsa.Sign(rand.Reader, priv, hash)
	if err != nil {
		return "", "", err
	}
	return fmt.Sprintf("%x", r), fmt.Sprintf("%x", s), nil
}

// VerifyHash checks a signature against a hash and a public key.
func VerifyHash(pub *ecdsa.PublicKey, hashHex, rHex, sHex string) bool {
	hash, err := hex.DecodeString(hashHex)
	if err != nil {
		return false
	}
	r := new(big.Int)
	s := new(big.Int)
	if _, ok := r.SetString(rHex, 16); !ok {
		return false
	}
	if _, ok := s.SetString(sHex, 16); !ok {
		return false
	}
	return ecdsa.Verify(pub, hash, r, s)
}
