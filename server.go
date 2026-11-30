package main

// server.go — the backend. This is the part Render will run.
//
// Run it locally with:
//   go run . serve
// Then open http://localhost:8080 in your browser.
//
// It is the same mini system as the CLI, but over HTTP:
//   POST /api/documents        { "file": "sample.txt", "text": "..." }
//   POST /api/documents/{id}/sign     { "signer": "signer" }
//   POST /api/documents/{id}/approve  { "approver": "approver" }
//   POST /api/documents/{id}/reject
//   GET  /api/documents/{id}/verify
//   GET  /api/documents/{id}/history
//   GET  /api/documents/{id}/qr      (a QR-code PNG, like a supermarket code)
//   GET  /api/documents
//   GET  /api/health
//
// The web page (index.html) is built into the server, so the
// backend serves the demo itself. On GitHub Pages the same page
// runs in the browser only. On Render it talks to this backend.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/skip2/go-qrcode"
)

//go:embed index.html
var indexHTML []byte

var (
	apiStore = NewStore()
	apiMu    sync.Mutex
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// docIDFrom extracts DOC-001 from /api/documents/DOC-001/sign etc.
func docIDFrom(path, prefix string) (string, string) {
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return "", ""
	}
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	return parts[0], action
}

func serve() {
	// Make sure keys and certificates exist, so signing works.
	for _, name := range []string{"maker", "signer", "approver"} {
		if _, err := os.Stat("keys/" + name + ".pem"); err != nil {
			_ = MakeKeys(name)
			_ = MakeCertificate(name)
		}
	}
	// Load any saved ledger, if there is one.
	if s, err := Load(); err == nil {
		apiStore = s
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "docsign-mini"})
	})

	mux.HandleFunc("/api/documents", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if r.Method == http.MethodGet {
			docs := []Document{}
			for _, d := range apiStore.Docs {
				docs = append(docs, d)
			}
			writeJSON(w, http.StatusOK, map[string]any{"documents": docs, "blocks": apiStore.Chain.Blocks})
			return
		}
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use GET or POST")
			return
		}
		var in struct {
			File string `json:"file"`
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, "bad JSON")
			return
		}
		if in.File == "" {
			in.File = "document.txt"
		}
		hash := HashText(in.Text)
		id := fmt.Sprintf("DOC-%03d", len(apiStore.Docs)+1)
		doc := NewDocument(id, in.File, hash, "maker")
		doc.Status = "PENDING"
		apiStore.Docs[id] = doc
		apiStore.Chain.Add(id, "REGISTER", "maker", "hash "+hash[:16]+"...")
		_ = apiStore.Save()
		writeJSON(w, http.StatusCreated, doc)
	})

	mux.HandleFunc("/api/documents/", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		id, action := docIDFrom(r.URL.Path, "/api/documents/")
		doc, ok := apiStore.Docs[id]
		if !ok {
			writeErr(w, http.StatusNotFound, "no document "+id)
			return
		}
		switch action {
		case "qr":
			if r.Method != http.MethodGet {
				writeErr(w, http.StatusMethodNotAllowed, "use GET")
				return
			}
			if doc.SignatureR == "" {
				writeErr(w, http.StatusBadRequest, "document is not signed yet")
				return
			}
			png, err := qrcode.Encode(VerificationText(doc), qrcode.Medium, 256)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
			return
		case "history":
			events := []Block{}
			for _, b := range apiStore.Chain.Blocks {
				if b.DocID == id {
					events = append(events, b)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"document": doc, "history": events})
			return
		case "verify":
			nowHash := HashText("")
			_ = nowHash
			// Verify the signature and the chain. The file text is not
			// stored server-side in this mini version, so we check the
			// signature against the stored hash and the chain.
			valid := true
			reason := "VALID"
			if doc.SignatureR != "" {
				pub, err := LoadPublicKey(doc.Signer)
				if err != nil || !VerifyHash(pub, doc.Hash, doc.SignatureR, doc.SignatureS) {
					valid = false
					reason = "signature does not match"
				}
			}
			if okChain, bad := apiStore.Chain.Verify(); !okChain {
				valid = false
				reason = fmt.Sprintf("chain block %d was changed", bad)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"document": doc, "valid": valid, "reason": reason,
				"qr_text": VerificationText(doc),
			})
			return
		case "sign", "approve", "reject":
			if r.Method != http.MethodPost {
				writeErr(w, http.StatusMethodNotAllowed, "use POST")
				return
			}
			var in struct {
				Signer   string `json:"signer"`
				Approver string `json:"approver"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			switch action {
			case "sign":
				if in.Signer == "" {
					in.Signer = "signer"
				}
				priv, err := LoadPrivateKey(in.Signer)
				if err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				rSig, sSig, err := SignHash(priv, doc.Hash)
				if err != nil {
					writeErr(w, http.StatusInternalServerError, err.Error())
					return
				}
				if err := CheckCertificate(in.Signer); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				if err := doc.Sign(in.Signer, rSig, sSig); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				doc.Timestamp, doc.TimestampHash = TrustedTimestamp(doc.Hash)
				apiStore.Docs[id] = doc
				apiStore.Chain.Add(id, "SIGN", in.Signer, "signed hash "+doc.Hash[:16]+"... at "+doc.Timestamp)
			case "approve":
				if in.Approver == "" {
					in.Approver = "approver"
				}
				if err := doc.Approve(in.Approver); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				apiStore.Docs[id] = doc
				apiStore.Chain.Add(id, "APPROVE", in.Approver, "second pair of eyes — approved")
			case "reject":
				if err := doc.Reject(); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				apiStore.Docs[id] = doc
				apiStore.Chain.Add(id, "REJECT", "approver", "rejected — fix it and upload a new version")
			}
			_ = apiStore.Save()
			writeJSON(w, http.StatusOK, doc)
			return
		case "":
			writeJSON(w, http.StatusOK, doc)
			return
		default:
			writeErr(w, http.StatusNotFound, "unknown action "+action)
			return
		}
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("docsign-mini backend running on http://localhost:" + port)
	fmt.Println("Open that link in your browser to see the demo.")
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		fail(err)
	}
}
