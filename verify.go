package main

// verify.go — checking a document, the same way in the CLI and the API.
// The deck (slide 4) says verification has three results:
// valid, changed, or not found.
//
// Four checks, in order:
//  1. Is the stored file still the same file? Re-hash it and compare.
//  2. Is the signature real? Check it with the signer's public key.
//  3. Is the certificate still valid? Not expired, not revoked (revocation
//     is not checked here — there is no revocation list in this prototype).
//  4. Is the ledger still whole? Check the chain.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// uploadedPath is where an uploaded PDF is kept on disk:
// data/uploads/DOC-001-v1-loan.pdf. The file itself stays off-chain —
// only its hash goes in the ledger, exactly like the real system.
func uploadedPath(d Document) string {
	return filepath.Join("data", "uploads", d.ID+"-v"+strconv.Itoa(d.Version)+"-"+filepath.Base(d.File))
}

// VerifyResult is the answer to a verification.
type VerifyResult struct {
	Valid  bool   `json:"valid"`
	Result string `json:"result"` // valid, changed, or not found
	Reason string `json:"reason"`
}

// VerifyDocument runs the four checks on one document.
func VerifyDocument(s *Store, d Document) VerifyResult {
	// 1. Is the stored file still the same file?
	data, err := os.ReadFile(uploadedPath(d))
	if err != nil {
		return VerifyResult{Valid: false, Result: "changed", Reason: "stored file could not be read: " + err.Error()}
	}
	if nowHash := HashBytes(data); nowHash != d.Hash {
		return VerifyResult{Valid: false, Result: "changed", Reason: "file was changed after upload"}
	}
	// 2 + 3. Is the signature real, and is the certificate still valid?
	if d.SignatureR != "" {
		if err := CheckCertificate(d.Signer); err != nil {
			return VerifyResult{Valid: false, Result: "changed", Reason: "certificate problem: " + err.Error()}
		}
		pub, err := LoadPublicKey(d.Signer)
		if err != nil || !VerifyHash(pub, d.Hash, d.SignatureR, d.SignatureS) {
			return VerifyResult{Valid: false, Result: "changed", Reason: "signature does not match"}
		}
	}
	// 4. Is the ledger still whole?
	if ok, bad := s.Chain.Verify(); !ok {
		return VerifyResult{Valid: false, Result: "changed", Reason: fmt.Sprintf("ledger block %d was changed", bad)}
	}
	return VerifyResult{Valid: true, Result: "valid", Reason: "VALID"}
}
