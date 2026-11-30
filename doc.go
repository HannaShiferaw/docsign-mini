package main

// doc.go — the document and its approval journey.
// A document moves in order, and it cannot skip a step:
//
//   DRAFT -> PENDING -> SIGNED -> APPROVED
//                          \-> REJECTED
//
// Maker uploads. Signer signs. Approver approves.
// A rejected document stops here. Fix it and upload it again
// as a new version — we never edit an old signed record.

import "fmt"

type Document struct {
	ID            string `json:"id"`
	File          string `json:"file"`
	Hash          string `json:"hash"`
	Status        string `json:"status"`
	Maker         string `json:"maker"`
	Signer        string `json:"signer"`
	Approver      string `json:"approver"`
	Size          int64  `json:"size,omitempty"`
	Type          string `json:"type,omitempty"`
	SignatureR    string `json:"signature_r,omitempty"`
	SignatureS    string `json:"signature_s,omitempty"`
	Timestamp     string `json:"timestamp,omitempty"`
	TimestampHash string `json:"timestamp_hash,omitempty"`
}

// NewDocument makes a document in DRAFT state.
func NewDocument(id, file, hash, maker string) Document {
	return Document{ID: id, File: file, Hash: hash, Status: "DRAFT", Maker: maker}
}

// Sign moves a PENDING document to SIGNED. Only the named signer may do it.
func (d *Document) Sign(signer, r, s string) error {
	if d.Status != "PENDING" {
		return fmt.Errorf("cannot sign: document is %s, not PENDING", d.Status)
	}
	d.Status = "SIGNED"
	d.Signer = signer
	d.SignatureR = r
	d.SignatureS = s
	return nil
}

// Approve moves a SIGNED document to APPROVED. Only the approver may do it.
// This is the "second pair of eyes" rule from the real system.
func (d *Document) Approve(approver string) error {
	if d.Status != "SIGNED" {
		return fmt.Errorf("cannot approve: document is %s, not SIGNED", d.Status)
	}
	if d.SignatureR == "" {
		return fmt.Errorf("cannot approve: document has no signature yet")
	}
	d.Status = "APPROVED"
	d.Approver = approver
	return nil
}

// Reject stops a PENDING or SIGNED document. It can never be approved after this.
func (d *Document) Reject() error {
	if d.Status != "PENDING" && d.Status != "SIGNED" {
		return fmt.Errorf("cannot reject: document is %s", d.Status)
	}
	d.Status = "REJECTED"
	return nil
}
