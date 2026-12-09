package main

// main.go — the commands. Start with the demo, it tells the whole story:
//
//   go run . demo
//
// Then try the steps one by one:
//
//   go run . keys
//   go run . upload sample.pdf
//   go run . sign DOC-001 signer
//   go run . approve DOC-001 approver
//   go run . reject DOC-002 "amount does not match"
//   go run . newversion DOC-002 sample.pdf
//   go run . verify DOC-001
//   go run . history DOC-001
//   go run . qr DOC-001
//   go run . list
//
// The four people in this prototype are:
//   maker    — uploads the PDF
//   signer   — signs it with their private key
//   approver — gives the final approval (the second pair of eyes),
//              or rejects it with a reason
//   verifier — reads and verifies only
//
// There is no handwritten signature here. The signature is a QR code,
// like the code scanned at a supermarket. Scan it and you see the
// document, its hash, who signed it and when — then verify checks it.

import (
	"fmt"
	"os"
	"path/filepath"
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
		needArg(3, "upload <file.pdf>")
		upload(os.Args[2])
	case "newversion":
		needArg(4, "newversion <doc-id> <file.pdf>")
		newVersion(os.Args[2], os.Args[3])
	case "sign":
		needArg(4, "sign <doc-id> <signer>")
		sign(os.Args[2], os.Args[3])
	case "approve":
		needArg(4, "approve <doc-id> <approver>")
		approve(os.Args[2], os.Args[3])
	case "reject":
		needArg(4, "reject <doc-id> <reason>")
		reject(os.Args[2], os.Args[3])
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
	fmt.Println("docsign-mini — the CBE Firma document signature prototype")
	fmt.Println()
	fmt.Println("  go run . serve                              Start the backend on http://localhost:8080")
	fmt.Println("  go run . demo                               Run the whole story once")
	fmt.Println("  go run . keys                               Make keys for maker, signer, approver, verifier")
	fmt.Println("  go run . upload sample.pdf                  Upload a PDF (hash it, register it)")
	fmt.Println("  go run . sign DOC-001 signer                Sign it with the signer's key")
	fmt.Println("  go run . approve DOC-001 approver           Approve it (only after signing)")
	fmt.Println("  go run . reject DOC-001 \"reason\"            Reject it, with a reason")
	fmt.Println("  go run . newversion DOC-001 sample.pdf      Upload a corrected file as a new version")
	fmt.Println("  go run . verify DOC-001                     Check the file, signature, certificate and chain")
	fmt.Println("  go run . history DOC-001                    Show every event for one document")
	fmt.Println("  go run . qr DOC-001                         Show the QR-code signature to scan")
	fmt.Println("  go run . list                               Show all documents")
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
	for _, name := range []string{"maker", "signer", "approver", "verifier"} {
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

// uploadFile reads a PDF from disk, checks it really is a PDF,
// and registers it as a document. It returns the document.
func uploadFile(s *Store, file string, id string, version int, maker string) (Document, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Document{}, err
	}
	if !isPDF(data, filepath.Base(file)) {
		return Document{}, fmt.Errorf("only PDF files are accepted — %s is not a PDF", file)
	}
	doc := NewDocument(id, version, filepath.Base(file), HashBytes(data), maker)
	doc.Size = int64(len(data))
	doc.Type = "application/pdf"
	if err := storeUpload(doc, data); err != nil {
		return Document{}, err
	}
	s.Docs[docKey(id, version)] = doc
	s.Chain.Add(id, version, doc.Hash, "", "UPLOAD", StatusUploaded)
	if err := s.Save(); err != nil {
		return Document{}, err
	}
	return doc, nil
}

func upload(file string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	if err := CheckUpload(RoleMaker); err != nil {
		fail(err)
	}
	id := s.NextDocID()
	doc, err := uploadFile(s, file, id, 1, "maker")
	if err != nil {
		fail(err)
	}
	fmt.Println("Uploaded", file)
	fmt.Println("Document:", doc.ID, "v"+fmt.Sprint(doc.Version), " Status: UPLOADED")
	fmt.Println("Hash (SHA-256):", doc.Hash)
	fmt.Println("Only the hash went on the ledger. The PDF itself stays off-chain.")
}

func newVersion(id, file string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	latest, ok := s.Latest(id)
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	if err := CheckNewVersion(&latest, RoleMaker); err != nil {
		fail(err)
	}
	doc, err := uploadFile(s, file, id, latest.Version+1, "maker")
	if err != nil {
		fail(err)
	}
	fmt.Println("Uploaded a corrected file as a new version.")
	fmt.Println("Document:", doc.ID, "v"+fmt.Sprint(doc.Version), " Status: UPLOADED")
	fmt.Println("Hash (SHA-256):", doc.Hash)
}

func sign(id, signer string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Latest(id)
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	priv, err := LoadPrivateKey(signer)
	if err != nil {
		fail(err)
	}
	// PKI: check the signer's certificate before trusting the signature.
	if err := CheckCertificate(signer); err != nil {
		fail(err)
	}
	r, sigS, err := SignHash(priv, doc.Hash)
	if err != nil {
		fail(err)
	}
	certID, err := CertID(signer)
	if err != nil {
		fail(err)
	}
	if err := SignDocument(&doc, signer, RoleOf(signer), r, sigS, certID); err != nil {
		fail(err)
	}
	doc.Timestamp, doc.TimestampHash = TrustedTimestamp(doc.Hash)
	s.Docs[docKey(id, doc.Version)] = doc
	s.Chain.Add(id, doc.Version, doc.Hash, certID, "SIGN", StatusSigned)
	if err := s.Save(); err != nil {
		fail(err)
	}
	fmt.Println("Signed", id, "v"+fmt.Sprint(doc.Version), "by", signer, " Status: SIGNED at", doc.Timestamp)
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
	doc, ok := s.Latest(id)
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	if err := ApproveDocument(&doc, approver, RoleOf(approver)); err != nil {
		fail(err)
	}
	s.Docs[docKey(id, doc.Version)] = doc
	s.Chain.Add(id, doc.Version, doc.Hash, doc.CertID, "APPROVE", StatusApproved)
	if err := s.Save(); err != nil {
		fail(err)
	}
	fmt.Println("Approved", id, "v"+fmt.Sprint(doc.Version), "by", approver, " Status: APPROVED")
	// The QR code is remade now, so a scan shows APPROVED, not just SIGNED.
	if err := MakeQRCode(doc); err != nil {
		fail(err)
	}
	_ = PrintQRCode(doc)
}

func reject(id, reason string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Latest(id)
	if !ok {
		fail(fmt.Errorf("no document %s", id))
	}
	if err := RejectDocument(&doc, "approver", RoleApprover, reason); err != nil {
		fail(err)
	}
	s.Docs[docKey(id, doc.Version)] = doc
	s.Chain.Add(id, doc.Version, doc.Hash, doc.CertID, "REJECT", StatusRejected)
	if err := s.Save(); err != nil {
		fail(err)
	}
	fmt.Println("Rejected", id, "v"+fmt.Sprint(doc.Version), " Status: REJECTED")
	fmt.Println("Reason:", reason)
	fmt.Println("This document can never be approved later. Upload a corrected file as a new version.")
}

func verify(id string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Latest(id)
	if !ok {
		fmt.Println("Result: NOT FOUND — no document", id)
		return
	}
	fmt.Println("Document:", id, "v"+fmt.Sprint(doc.Version), " Status:", doc.Status)
	fmt.Println("Hash (SHA-256):", doc.Hash)
	res := VerifyDocument(s, doc)
	fmt.Println("Result:", res.Result)
	fmt.Println("Reason:", res.Reason)
	if res.Valid && doc.SignatureR != "" {
		_ = PrintQRCode(doc)
	}
}

func showQR(id string) {
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, ok := s.Latest(id)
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
		fmt.Printf("  #%d %s  v%d %s — %s  (hash %s...)\n",
			b.Index, b.Time, b.Version, b.Event, b.Status, b.Hash[:12])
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
	for _, d := range s.LatestDocs() {
		fmt.Printf("  %s  v%d  %-10s %s  hash %s...\n", d.ID, d.Version, d.Status, d.File, d.Hash[:16])
	}
}

// demo runs the whole story in one go, from a clean start.
func demo() {
	_ = os.Remove(ledgerFile)
	_ = os.RemoveAll("data/uploads")
	makeKeys()
	fmt.Println()
	if err := WriteSamplePDF("sample.pdf"); err != nil {
		fail(err)
	}
	fmt.Println("Made sample.pdf — a one-page sample loan agreement.")
	fmt.Println()
	fmt.Println("--- 1. Maker uploads a loan agreement (PDF) ---")
	upload("sample.pdf")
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
	fmt.Println("--- 5. Full history, from the ledger ---")
	history("DOC-001")
	fmt.Println()
	fmt.Println("--- 6. A second document is rejected, with a reason ---")
	upload("sample.pdf")
	reject("DOC-002", "amount does not match the approved limit")
	fmt.Println()
	fmt.Println("--- 7. A rejected document can never be approved ---")
	s, err := Load()
	if err != nil {
		fail(err)
	}
	doc, _ := s.Latest("DOC-002")
	if err := ApproveDocument(&doc, "approver", RoleApprover); err != nil {
		fmt.Println("Approve was refused, as it should be:", err)
	}
	fmt.Println()
	fmt.Println("--- 8. What if someone changes the file afterwards? ---")
	fmt.Println("Try it: edit the PDF under data/uploads/, then run: go run . verify DOC-001")
	fmt.Println("The file check will fail, because the hash will not match any more.")
}
