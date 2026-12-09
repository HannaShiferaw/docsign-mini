package main

// rules.go — the chaincode rules, as a small module.
// In the real system these rules live in Go chaincode on the
// Fabric network, and the network enforces them. Here this file
// plays that part: every step, in the CLI and in the web API,
// must pass through these checks first.
//
// The deck (slide 11) lists four rules:
//   Authorisation — only a signer may sign; only an approver may approve.
//   Sequence      — approvals must follow the prescribed order.
//   Identification — each document has a unique ID and version.
//   Status control — UPLOADED -> SIGNED -> APPROVED, or REJECTED.

import "fmt"

// CheckUpload: only a maker may upload a document.
func CheckUpload(role string) error {
	if role != RoleMaker {
		return fmt.Errorf("only a maker may upload — your role is %s", role)
	}
	return nil
}

// SignDocument is the full signing step: role check, then the
// signature is written on the document by the caller first.
func SignDocument(d *Document, signer, role, r, s, certID string) error {
	if role != RoleSigner {
		return fmt.Errorf("only a signer may sign — your role is %s", role)
	}
	return d.Sign(signer, r, s, certID)
}

// ApproveDocument: only an approver may approve, and only a SIGNED document.
func ApproveDocument(d *Document, approver, role string) error {
	if role != RoleApprover {
		return fmt.Errorf("only an approver may approve — your role is %s", role)
	}
	return d.Approve(approver)
}

// RejectDocument: only an approver may reject, and only an UPLOADED or
// SIGNED document. A reason is required, and it is recorded.
func RejectDocument(d *Document, approver, role, reason string) error {
	if role != RoleApprover {
		return fmt.Errorf("only an approver may reject — your role is %s", role)
	}
	return d.Reject(reason)
}

// CheckNewVersion: a corrected document is a new version, and a new
// version may only be made from a REJECTED document.
func CheckNewVersion(d *Document, role string) error {
	if role != RoleMaker {
		return fmt.Errorf("only a maker may upload a new version — your role is %s", role)
	}
	if d.Status != StatusRejected {
		return fmt.Errorf("a new version is only made from a rejected document — this one is %s", d.Status)
	}
	return nil
}
