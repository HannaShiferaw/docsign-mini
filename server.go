package main

// server.go — the backend. This is the part Render will run.
//
// Run it locally with:
//   go run . serve
// Then open http://localhost:8080 in your browser.
//
// It is the same mini system as the CLI, but over HTTP:
//   POST /api/documents/upload   (a real file, form field "file" — PDF, Word, image...)
//   GET  /api/documents/{id}/file   (view the uploaded document back, e.g. the approved PDF)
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
	"io"
	"net/http"
	"os"
	"path/filepath"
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

// uploadedPath is where a file uploaded through the UI is kept on disk:
// data/uploads/DOC-001-loan.pdf. The file itself stays off-chain —
// only its hash goes in the ledger, exactly like the real system.
func uploadedPath(doc Document) string {
	return filepath.Join("data", "uploads", doc.ID+"-"+filepath.Base(doc.File))
}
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

	// Upload a real file (PDF, Word, image...) from the web UI.
	// POST /api/documents/upload, form field "file" (max 10 MB).
	// The file is saved under data/uploads/, its SHA-256 hash is
	// registered, and only the hash goes on the chain.
	mux.HandleFunc("/api/documents/upload", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST with a file")
			return
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, "could not read upload: "+err.Error())
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "no file — choose a file first")
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if len(data) == 0 {
			writeErr(w, http.StatusBadRequest, "that file is empty")
			return
		}
		id := fmt.Sprintf("DOC-%03d", len(apiStore.Docs)+1)
		doc := NewDocument(id, hdr.Filename, HashBytes(data), "maker")
		doc.Status = "PENDING"
		doc.Size = hdr.Size
		doc.Type = hdr.Header.Get("Content-Type")
		if err := os.MkdirAll(filepath.Join("data", "uploads"), 0755); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := os.WriteFile(uploadedPath(doc), data, 0644); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		apiStore.Docs[id] = doc
		apiStore.Chain.Add(id, "REGISTER", "maker", "hash "+doc.Hash[:16]+"...")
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
		case "file":
			// Serve the uploaded file back so the UI can show it.
			// This is the "view the approved document" view.
			if r.Method != http.MethodGet {
				writeErr(w, http.StatusMethodNotAllowed, "use GET")
				return
			}
			path := uploadedPath(doc)
			data, err := os.ReadFile(path)
			if err != nil {
				writeErr(w, http.StatusNotFound, "no stored file for "+id+" — it was uploaded as text, or on another computer")
				return
			}
			ctype := doc.Type
			if ctype == "" {
				ctype = http.DetectContentType(data)
			}
			w.Header().Set("Content-Type", ctype)
			w.Header().Set("Content-Disposition", `inline; filename="`+doc.File+`"`)
			_, _ = w.Write(data)
			return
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
			// 1. Is the stored file still the same file? Re-hash it
			// and compare with the hash registered at upload.
			valid := true
			reason := "VALID"
			if data, err := os.ReadFile(uploadedPath(doc)); err == nil {
				if nowHash := HashBytes(data); nowHash != doc.Hash {
					valid = false
					reason = "file was changed after upload"
				}
			}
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
