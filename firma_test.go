package main

import (
	"os"
	"testing"
)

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
	d := NewDocument("DOC-001", 1, "loan.pdf", "abc", "maker")
	if err := ApproveDocument(&d, "approver", RoleApprover); err == nil {
		t.Fatal("approved a document before it was signed")
	}
	if err := SignDocument(&d, "signer", RoleSigner, "r", "s", "cert1"); err != nil {
		t.Fatal(err)
	}
	if err := ApproveDocument(&d, "approver", RoleApprover); err != nil {
		t.Fatal(err)
	}
	if d.Status != StatusApproved {
		t.Fatalf("expected APPROVED, got %s", d.Status)
	}
}

// The wrong role must not be able to sign or approve.
func TestRoleChecks(t *testing.T) {
	d := NewDocument("DOC-001", 1, "loan.pdf", "abc", "maker")
	if err := SignDocument(&d, "maker", RoleMaker, "r", "s", "cert1"); err == nil {
		t.Fatal("a maker was allowed to sign")
	}
	if err := SignDocument(&d, "signer", RoleSigner, "r", "s", "cert1"); err != nil {
		t.Fatal(err)
	}
	if err := ApproveDocument(&d, "signer", RoleSigner); err == nil {
		t.Fatal("a signer was allowed to approve")
	}
	if err := RejectDocument(&d, "signer", RoleSigner, "no"); err == nil {
		t.Fatal("a signer was allowed to reject")
	}
}

// A rejected document can never be approved later, and a new
// version is the only way forward.
func TestRejectBlocksApproval(t *testing.T) {
	d := NewDocument("DOC-001", 1, "loan.pdf", "abc", "maker")
	if err := RejectDocument(&d, "approver", RoleApprover, "amount is wrong"); err != nil {
		t.Fatal(err)
	}
	if d.Status != StatusRejected {
		t.Fatalf("expected REJECTED, got %s", d.Status)
	}
	if d.RejectReason != "amount is wrong" {
		t.Fatal("reject reason was not recorded")
	}
	if err := ApproveDocument(&d, "approver", RoleApprover); err == nil {
		t.Fatal("a rejected document was approved")
	}
	if err := SignDocument(&d, "signer", RoleSigner, "r", "s", "cert1"); err == nil {
		t.Fatal("a rejected document was signed")
	}
	// A new version may only be made from a rejected document.
	if err := CheckNewVersion(&d, RoleMaker); err != nil {
		t.Fatal("a new version should be allowed from a rejected document:", err)
	}
	d2 := NewDocument("DOC-002", 1, "loan.pdf", "abc", "maker")
	if err := CheckNewVersion(&d2, RoleMaker); err == nil {
		t.Fatal("a new version was allowed from a document that was not rejected")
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
	if id, err := CertID("testcert"); err != nil || id == "" {
		t.Fatal("certificate ID was empty:", err)
	}
}

// A QR code must be made, and its text must hold the document id, version and hash.
func TestQRCode(t *testing.T) {
	d := Document{ID: "DOC-001", Version: 1, File: "loan.pdf", Hash: HashText("loan"), Status: StatusSigned, Signer: "signer", SignatureR: "abc123", Timestamp: "2026-12-09T10:00:00Z"}
	text := VerificationText(d)
	if len(text) < 20 || !contains(text, d.Hash) || !contains(text, "DOC-001") || !contains(text, "v1") {
		t.Fatal("QR text does not hold the document id, version and hash")
	}
	if _, err := QRBytes(d); err != nil {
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
	c.Add("DOC-001", 1, "hash1", "", "UPLOAD", StatusUploaded)
	c.Add("DOC-001", 1, "hash1", "cert1", "SIGN", StatusSigned)
	if ok, _ := c.Verify(); !ok {
		t.Fatal("clean chain did not verify")
	}
	c.Blocks[0].Status = StatusApproved // someone changed history
	if ok, _ := c.Verify(); ok {
		t.Fatal("changed chain still verified — tampering was not caught")
	}
}

// The sample PDF must be a real PDF that starts with %PDF.
func TestSamplePDF(t *testing.T) {
	if err := WriteSamplePDF("sample-test.pdf"); err != nil {
		t.Fatal(err)
	}
	defer os.Remove("sample-test.pdf")
	data, err := os.ReadFile("sample-test.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if !isPDF(data, "sample-test.pdf") {
		t.Fatal("sample PDF was not recognised as a PDF")
	}
	if len(data) < 100 {
		t.Fatal("sample PDF is suspiciously small")
	}
}

// Verifying a document whose stored file was changed must say "changed".
func TestVerifyChanged(t *testing.T) {
	dir := t.TempDir()
	old, _ := os.Getwd()
	defer os.Chdir(old)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if err := WriteSamplePDF("sample.pdf"); err != nil {
		t.Fatal(err)
	}
	s := NewStore()
	doc, err := uploadFile(s, "sample.pdf", "DOC-001", 1, "maker")
	if err != nil {
		t.Fatal(err)
	}
	if res := VerifyDocument(s, doc); !res.Valid || res.Result != "valid" {
		t.Fatalf("clean document did not verify: %s", res.Reason)
	}
	// Change one byte in the stored file.
	p := uploadedPath(doc)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-10] ^= 0xFF
	if err := os.WriteFile(p, data, 0644); err != nil {
		t.Fatal(err)
	}
	if res := VerifyDocument(s, doc); res.Valid || res.Result != "changed" {
		t.Fatalf("changed document still verified: %+v", res)
	}
}
