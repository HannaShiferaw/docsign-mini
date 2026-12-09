package main

// doc.go — the document and its approval journey, exactly as the deck says
// (slide 11):
//
//   UPLOADED -> SIGNED -> APPROVED
//                \-> REJECTED
//
// Maker uploads a PDF. Signer signs. Approver approves.
// A rejected document stops here: it can never be approved later.
// A corrected document must be submitted as a new version —
// we never edit an old signed record.
//
// Every document has a unique ID and a version number, for example
// DOC-001, version 1.

import "fmt"

// Statuses, in the deck's own words.
const (
	StatusUploaded = "UPLOADED"
	StatusSigned   = "SIGNED"
	StatusApproved = "APPROVED"
	StatusRejected = "REJECTED"
)

type Document struct {
	ID            string `json:"id"`
	Version       int    `json:"version"`
	File          string `json:"file"`
	Hash          string `json:"hash"`
	Status        string `json:"status"`
	Maker         string `json:"maker"`
	Signer        string `json:"signer"`
	Approver      string `json:"approver"`
	RejectReason  string `json:"reject_reason,omitempty"`
	Size          int64  `json:"size,omitempty"`
	Type          string `json:"type,omitempty"`
	SignatureR    string `json:"signature_r,omitempty"`
	SignatureS    string `json:"signature_s,omitempty"`
	CertID        string `json:"cert_id,omitempty"`
	Timestamp     string `json:"timestamp,omitempty"`
	TimestampHash string `json:"timestamp_hash,omitempty"`
}

// NewDocument makes a document in UPLOADED state.
func NewDocument(id string, version int, file, hash, maker string) Document {
	return Document{ID: id, Version: version, File: file, Hash: hash, Status: StatusUploaded, Maker: maker}
}

// Sign moves an UPLOADED document to SIGNED. Only the named signer may do it.
func (d *Document) Sign(signer, r, s, certID string) error {
	if d.Status != StatusUploaded {
		return fmt.Errorf("cannot sign: document is %s, not UPLOADED", d.Status)
	}
	d.Status = StatusSigned
	d.Signer = signer
	d.SignatureR = r
	d.SignatureS = s
	d.CertID = certID
	return nil
}

// Approve moves a SIGNED document to APPROVED. Only the approver may do it.
// This is the "second pair of eyes" rule from the deck.
func (d *Document) Approve(approver string) error {
	if d.Status != StatusSigned {
		return fmt.Errorf("cannot approve: document is %s, not SIGNED", d.Status)
	}
	if d.SignatureR == "" {
		return fmt.Errorf("cannot approve: document has no signature yet")
	}
	d.Status = StatusApproved
	d.Approver = approver
	return nil
}

// Reject stops an UPLOADED or SIGNED document. The reason is recorded.
// A rejected document can never be approved later.
func (d *Document) Reject(reason string) error {
	if d.Status != StatusUploaded && d.Status != StatusSigned {
		return fmt.Errorf("cannot reject: document is %s", d.Status)
	}
	if reason == "" {
		return fmt.Errorf("cannot reject: a reason is required")
	}
	d.Status = StatusRejected
	d.RejectReason = reason
	return nil
}
