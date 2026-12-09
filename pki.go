package main

// pki.go — PKI in small words.
//
// PKI means Public Key Infrastructure. It is the system that ties
// a public key to a real person, so a signature means something.
//
//   private key  — secret, only the signer has it. It makes the signature.
//   public key   — anyone can have it. It checks the signature.
//   certificate  — a signed paper (an X.509 file) that says
//                  "this public key belongs to this person".
//                  A Certificate Authority (CA) signs it.
//
// In the real CBE system the CA would be the bank's own CA, and
// Legal must confirm whether a Fabric CA certificate is enough.
// Here we are our own small CA: each person makes a self-signed
// certificate, so you can see the shape of it. The certificate
// holds the name, the public key, when it is valid, and what it
// may be used for. A certificate that is expired, or that does
// not match the key, must not be trusted.

import (
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// MakeCertificate makes a self-signed X.509 certificate for a person
// and saves it as keys/<name>.cert.pem. Valid for 1 year.
func MakeCertificate(name string) error {
	if err := os.MkdirAll("keys", 0755); err != nil {
		return err
	}
	priv, err := LoadPrivateKey(name)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   name + " — CBE Firma",
			Organization: []string{"Commercial Bank of Ethiopia (prototype)"},
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		BasicConstraintsValid: true,
		IsCA:                  true, // self-signed: this person is their own mini-CA here
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &priv.PublicKey, priv)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return os.WriteFile(filepath.Join("keys", name+".cert.pem"), certPEM, 0644)
}

// LoadCertificate reads a certificate back from keys/<name>.cert.pem.
func LoadCertificate(name string) (*x509.Certificate, error) {
	data, err := os.ReadFile(filepath.Join("keys", name+".cert.pem"))
	if err != nil {
		return nil, fmt.Errorf("no certificate for %s — run: go run . keys", name)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("bad certificate file for %s", name)
	}
	return x509.ParseCertificate(block.Bytes)
}

// CertID is the short reference for a certificate: its serial number.
// This is the "signer reference" written on the ledger, next to the hash.
func CertID(name string) (string, error) {
	cert, err := LoadCertificate(name)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", cert.SerialNumber), nil
}

// CheckCertificate checks a certificate the way a verifier must:
// is it expired? Is it not yet valid? Does its public key match
// the signer's public key? In the real system we would also check
// that a trusted CA signed it, and that it was not revoked.
func CheckCertificate(name string) error {
	cert, err := LoadCertificate(name)
	if err != nil {
		return err
	}
	now := time.Now()
	if now.Before(cert.NotBefore) {
		return fmt.Errorf("certificate for %s is not valid yet", name)
	}
	if now.After(cert.NotAfter) {
		return fmt.Errorf("certificate for %s has expired", name)
	}
	pub, err := LoadPublicKey(name)
	if err != nil {
		return err
	}
	// Compare the raw public key bytes.
	certBytes, _ := x509.MarshalPKIXPublicKey(cert.PublicKey)
	pubBytes, _ := x509.MarshalPKIXPublicKey(pub)
	if string(certBytes) != string(pubBytes) {
		return fmt.Errorf("certificate for %s does not match the public key", name)
	}
	fmt.Printf("Certificate check: OK — %s, valid until %s\n",
		cert.Subject.CommonName, cert.NotAfter.Format("2006-01-02"))
	return nil
}

// TrustedTimestamp is a simple timestamp proof: the time, plus a
// hash of (document hash + time). In the real system a trusted
// Timestamp Authority (RFC 3161) signs this, so no one can fake
// the time by changing their computer clock. Here the chain itself
// is the second witness: the time is also written in the block.
func TrustedTimestamp(docHash string) (string, string) {
	now := time.Now().UTC().Format(time.RFC3339)
	stampHash := HashText(docHash + "|" + now)
	return now, stampHash
}
