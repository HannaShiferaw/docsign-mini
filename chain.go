package main

// chain.go — a tiny hash-linked ledger. This is NOT Hyperledger Fabric.
// It is a small model of the same idea, so you can see it work:
// every event is a block, every block points to the block before it,
// and changing an old block breaks every block after it.
//
// Each block holds exactly what the deck says is recorded on the
// blockchain (slide 11): document ID, version, hash (SHA-256),
// signer reference (certificate ID), timestamp, event and status.
// The document itself is never recorded here.
//
// In the real CBE system, Fabric does this job with many computers
// (peers), identities and rules. Here one file plays that part.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// Block is one event in the story of a document:
// UPLOAD, SIGN, APPROVE or REJECT.
type Block struct {
	Index     int    `json:"index"`
	Time      string `json:"time"`
	DocID     string `json:"doc_id"`
	Version   int    `json:"version"`
	DocHash   string `json:"doc_hash"`
	SignerRef string `json:"signer_ref"`
	Event     string `json:"event"`
	Status    string `json:"status"`
	PrevHash  string `json:"prev_hash"`
	Hash      string `json:"hash"`
}

// Chain is the list of blocks, in order.
type Chain struct {
	Blocks []Block `json:"blocks"`
}

// blockHash is the fingerprint of one block. It covers everything
// in the block, including the previous block's hash. That link is
// what makes the chain tamper-evident.
func blockHash(b Block) string {
	text := fmt.Sprintf("%d|%s|%s|%d|%s|%s|%s|%s|%s",
		b.Index, b.Time, b.DocID, b.Version, b.DocHash, b.SignerRef, b.Event, b.Status, b.PrevHash)
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Add puts a new block on the end of the chain.
func (c *Chain) Add(docID string, version int, docHash, signerRef, event, status string) Block {
	prev := ""
	if len(c.Blocks) > 0 {
		prev = c.Blocks[len(c.Blocks)-1].Hash
	}
	b := Block{
		Index:     len(c.Blocks),
		Time:      time.Now().Format(time.RFC3339),
		DocID:     docID,
		Version:   version,
		DocHash:   docHash,
		SignerRef: signerRef,
		Event:     event,
		Status:    status,
		PrevHash:  prev,
	}
	b.Hash = blockHash(b)
	c.Blocks = append(c.Blocks, b)
	return b
}

// Verify checks the whole chain: every hash must be correct and
// every block must point to the real hash of the block before it.
// It returns false, and the bad block number, if anything was changed.
func (c *Chain) Verify() (bool, int) {
	for i, b := range c.Blocks {
		if b.Hash != blockHash(b) {
			return false, i
		}
		if i == 0 {
			if b.PrevHash != "" {
				return false, i
			}
			continue
		}
		if b.PrevHash != c.Blocks[i-1].Hash {
			return false, i
		}
	}
	return true, -1
}
