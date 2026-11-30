package main

// main.go — the commands. Start with the demo, it tells the whole story:
//
//   go run . demo
//
// Then try the steps one by one:
//
//   go run . keys
//   go run . upload sample.txt
//   go run . sign DOC-001 signer
//   go run . approve DOC-001 approver
//   go run . verify DOC-001
//   go run . history DOC-001
//   go run . qr DOC-001
//   go run . list
//
// The three people in this mini system are:
//   maker    — uploads the document
//   signer   — signs it with their private key
//   approver — gives the final approval (the second pair of eyes)
//
// There is no handwritten signature here. The signature is a QR code,
// like the code scanned at a supermarket. Scan it and you see the
// document, its hash, who signed it and when — then verify checks it.

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		return
	}
	switch os.Args[1] {
	case "serve":
		serve()
	case "demo":
		demo()
	case "keys":
		makeKeys()
	case "upload":
		needArg(3, "upload <file>")
		upload(os.Args[2])
	case "sign":
		needArg(4, "sign <doc-id> <signer>")
		sign(os.Args[2], os.Args[3])
	case "approve":
		needArg(4, "approve <doc-id> <approver>")
		approve(os.Args[2], os.Args[3])
	case "reject":
		needArg(3, "reject <doc-id>")
		reject(os.Args[2])
	case "verify":
		needArg(3, "verify <doc-id>")
		verify(os.Args[2])
	case "history":
		needArg(3, "history <doc-id>")
		history(os.Args[2])
	case "qr":
		needArg(3, "qr <doc-id>")
		showQR(os.Args[2])
	case "list":
		list()
	default:
		usage()
	}
}

func usage() {
	fmt.Println("docsign-mini — a tiny document signature system")
	fmt.Println()
	fmt.Println("  go run . serve                   Start the backend on http://localhost:8080")
	fmt.Println("  go run . demo                    Run the whole story once")
	fmt.Println("  go run . keys                    Make keys for maker, signer, approver")
	fmt.Println("  go run . upload sample.txt       Upload a file (hash it, register it)")
	fmt.Println("  go run . sign DOC-001 signer     Sign it with the signer's key")
	fmt.Println("  go run . approve DOC-001 approver  Approve it (only after signing)")
	fmt.Println("  go run . reject DOC-001          Reject it")
	fmt.Println("  go run . verify DOC-001          Check the file, signature, certificate and chain")
	fmt.Println("  go run . history DOC-001         Show every event for one document")
	fmt.Println("  go run . qr DOC-001              Show the QR-code signature to scan")
	fmt.Println("  go run . list                    Show all documents")
}

func needArg(n int, want string) {
	if len(os.Args) < n {
		fmt.Println("Use: go run .", want)
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Println("Error:", err)
	os.Exit(1)
}

func makeKeys() {
	for _, name := range []string{"maker", "signer", "approver"} {
		if err := MakeKeys(name); err != nil {
			fail(err)
		}
		fmt.Println("Made keys for", name, "(keys/"+name+".pem is secret, keys/"+name+".pub.pem can be shared)")
		// PKI: a certificate ties the public key to this person.
		if err := MakeCertificate(name); err != nil {
			fail(err)
		}
		fmt.Println("Made certificate for", name, "(keys/"+name+".cert.pem — X.509, valid 1 year)")
	}
}

func nextDocID(s *Store) string {
	return fmt.Sprintf("DOC-%03d", len(s.Docs)+1)
}

func upload(file string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	hash, err := HashFile(file)
	if err != nil {
		fail(err)
	}
	id := nextDocID(s)
	doc := NewDocument(id, file, hash, "maker")
	doc.Status = "PENDING"
	s.Docs[id] = doc
	s.Chain.Add(id, "REGISTER", "maker", "hash "+hash[:16]+"...")
	if err := s.Save(); err != nil {
		fail(err)
	}
	fmt.Println("Uploaded", file)
	fmt.Println("Document:", id, " Status: PENDING")
	fmt.Println("Hash (SHA-256):", hash)
	fmt.Println("Only the hash went on the chain. The file itself stays off-chain.")
}

func sign(id, signer string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Docs[id]
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	priv, err := LoadPrivateKey(signer)
	if err != nil {
		fail(err)
	}
	r, sigS, err := SignHash(priv, doc.Hash)
	if err != nil {
		fail(err)
	}
	if err := doc.Sign(signer, r, sigS); err != nil {
		fail(err)
	}
	// PKI + timestamp: check the signer's certificate, then stamp the time.
	if err := CheckCertificate(signer); err != nil {
		fail(err)
	}
	doc.Timestamp, doc.TimestampHash = TrustedTimestamp(doc.Hash)
	s.Docs[id] = doc
	s.Chain.Add(id, "SIGN", signer, "signed hash "+doc.Hash[:16]+"... at "+doc.Timestamp)
	if err := s.Save(); err != nil {
		fail(err)
	}
	fmt.Println("Signed", id, "by", signer, " Status: SIGNED at", doc.Timestamp)
	if err := MakeQRCode(doc); err != nil {
		fail(err)
	}
	fmt.Println("QR-code signature made. No handwriting — scan the code to verify.")
	_ = PrintQRCode(doc)
}

func approve(id, approver string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Docs[id]
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	if err := doc.Approve(approver); err != nil {
		fail(err)
	}
	s.Docs[id] = doc
	s.Chain.Add(id, "APPROVE", approver, "second pair of eyes — approved")
	if err := s.Save(); err != nil {
		fail(err)
	}
	fmt.Println("Approved", id, "by", approver, " Status: APPROVED")
	// The QR code is remade now, so a scan shows APPROVED, not just SIGNED.
	if err := MakeQRCode(doc); err != nil {
		fail(err)
	}
	_ = PrintQRCode(doc)
}

func reject(id string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Docs[id]
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	if err := doc.Reject(); err != nil {
		fail(err)
	}
	s.Docs[id] = doc
	s.Chain.Add(id, "REJECT", "approver", "rejected — fix it and upload a new version")
	if err := s.Save(); err != nil {
		fail(err)
	}
	fmt.Println("Rejected", id, " Status: REJECTED")
}

func verify(id string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Docs[id]
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	fmt.Println("Document:", id, " Status:", doc.Status)
	// 1. Is the file still the same file?
	now, err := HashFile(doc.File)
	if err != nil {
		fail(err)
	}
	if now == doc.Hash {
		fmt.Println("File check: OK — the file has not changed since upload.")
	} else {
		fmt.Println("File check: FAILED — the file was changed after upload!")
		fmt.Println("  Old hash:", doc.Hash)
		fmt.Println("  New hash:", now)
		return
	}
	// 2. Is the signature real? First check the PKI certificate.
	if doc.Signer != "" {
		if err := CheckCertificate(doc.Signer); err != nil {
			fmt.Println("Certificate check: FAILED —", err)
			return
		}
	}
	if doc.Timestamp != "" {
		fmt.Println("Timestamp:", doc.Timestamp, " (timestamp hash", doc.TimestampHash[:16]+"...)")
	}
	// 3. Is the signature real?
	if doc.SignatureR == "" {
		fmt.Println("Signature check: no signature yet.")
	} else {
		pub, err := LoadPublicKey(doc.Signer)
		if err != nil {
			fail(err)
		}
		if VerifyHash(pub, doc.Hash, doc.SignatureR, doc.SignatureS) {
			fmt.Println("Signature check: OK — signed by", doc.Signer)
		} else {
			fmt.Println("Signature check: FAILED — this signature does not match.")
			return
		}
	}
	// 4. Is the chain still whole?
	if ok, bad := s.Chain.Verify(); ok {
		fmt.Println("Chain check: OK —", len(s.Chain.Blocks), "blocks, none changed.")
	} else {
		fmt.Println("Chain check: FAILED — block", bad, "was changed!")
		return
	}
	fmt.Println("Result: VALID")
	if doc.SignatureR != "" {
		_ = PrintQRCode(doc)
	}
}

func showQR(id string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Docs[id]
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	if doc.SignatureR == "" {
		fmt.Println("No QR code yet — sign the document first: go run . sign", id, "signer")
		return
	}
	if err := MakeQRCode(doc); err != nil {
		fail(err)
	}
	_ = PrintQRCode(doc)
}

func history(id string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	fmt.Println("History for", id)
	for _, b := range s.Chain.Blocks {
		if b.DocID != id {
			continue
		}
		fmt.Printf("  #%d %s  %s by %s — %s  (hash %s...)\n",
			b.Index, b.Time, b.Action, b.Actor, b.Detail, b.Hash[:12])
	}
}

func list() {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	if len(s.Docs) == 0 {
		fmt.Println("No documents yet. Try: go run . demo")
		return
	}
	for _, d := range s.Docs {
		fmt.Printf("  %s  %-10s %s  hash %s...\n", d.ID, d.Status, d.File, d.Hash[:16])
	}
}

// demo runs the whole story in one go, from a clean start.
func demo() {
	_ = os.Remove(ledgerFile)
	makeKeys()
	fmt.Println()
	fmt.Println("--- 1. Maker uploads a loan agreement ---")
	upload("sample.txt")
	fmt.Println()
	fmt.Println("--- 2. Signer signs it ---")
	sign("DOC-001", "signer")
	fmt.Println()
	fmt.Println("--- 3. Approver approves it (second pair of eyes) ---")
	approve("DOC-001", "approver")
	fmt.Println()
	fmt.Println("--- 4. Anyone verifies it ---")
	verify("DOC-001")
	fmt.Println()
	fmt.Println("--- 5. Full history, from the chain ---")
	history("DOC-001")
	fmt.Println()
	fmt.Println("--- 6. What if someone changes the file afterwards? ---")
	fmt.Println("Try it: edit sample.txt, then run: go run . verify DOC-001")
	fmt.Println("The file check will fail, because the hash will not match any more.")
}
