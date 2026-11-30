package main

import "testing"

// A changed file must give a different hash.
func TestHashChanges(t *testing.T) {
	if HashText("hello") == HashText("hellp") {
		t.Fatal("hash did not change when the text changed")
	}
}

// A signature must verify, and a different hash must not verify.
func TestSignAndVerify(t *testing.T) {
	if err := MakeKeys("test"); err != nil {
		t.Fatal(err)
	}
	priv, err := LoadPrivateKey("test")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := LoadPublicKey("test")
	if err != nil {
		t.Fatal(err)
	}
	hash := HashText("loan agreement")
	r, s, err := SignHash(priv, hash)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyHash(pub, hash, r, s) {
		t.Fatal("real signature did not verify")
	}
	if VerifyHash(pub, HashText("a different document"), r, s) {
		t.Fatal("signature verified a document it did not sign")
	}
}

// The approval journey must go in order, and approve before sign must fail.
func TestApprovalOrder(t *testing.T) {
	d := NewDocument("DOC-001", "sample.txt", "abc", "maker")
	d.Status = "PENDING"
	if err := d.Approve("approver"); err == nil {
		t.Fatal("approved a document before it was signed")
	}
	if err := d.Sign("signer", "r", "s"); err != nil {
		t.Fatal(err)
	}
	if err := d.Approve("approver"); err != nil {
		t.Fatal(err)
	}
	if d.Status != "APPROVED" {
		t.Fatalf("expected APPROVED, got %s", d.Status)
	}
}

// A certificate must be made, must be valid, and must match the key.
func TestPKICertificate(t *testing.T) {
	if err := MakeKeys("testcert"); err != nil {
		t.Fatal(err)
	}
	if err := MakeCertificate("testcert"); err != nil {
		t.Fatal(err)
	}
	if err := CheckCertificate("testcert"); err != nil {
		t.Fatal(err)
	}
}

// A QR code must be made, and its text must hold the document hash.
func TestQRCode(t *testing.T) {
	d := Document{ID: "DOC-001", File: "sample.txt", Hash: HashText("loan"), Status: "SIGNED", Signer: "signer", SignatureR: "abc123", Timestamp: "2026-11-30T10:00:00Z"}
	text := VerificationText(d)
	if len(text) < 20 || !contains(text, d.Hash) || !contains(text, "DOC-001") {
		t.Fatal("QR text does not hold the document id and hash")
	}
	if err := MakeQRCode(d); err != nil {
		t.Fatal(err)
	}
}

func contains(s, part string) bool {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return true
		}
	}
	return false
}

// Changing a block after it was written must break the chain.
func TestChainTamper(t *testing.T) {
	c := &Chain{}
	c.Add("DOC-001", "REGISTER", "maker", "first")
	c.Add("DOC-001", "SIGN", "signer", "second")
	if ok, _ := c.Verify(); !ok {
		t.Fatal("clean chain did not verify")
	}
	c.Blocks[0].Detail = "someone changed this"
	if ok, _ := c.Verify(); ok {
		t.Fatal("changed chain still verified — tampering was not caught")
	}
}
