package main

// server.go — the backend. This is the part Render will run.
//
// Run it locally with:
//   go run . serve
// Then open http://localhost:8080 in your browser.
//
// First log in, as one of the four demo accounts:
//   maker / maker123      — uploads documents
//   signer / signer123    — signs them
//   approver / approver123 — approves or rejects them
//   verifier / verifier123 — reads and verifies only
//
// Every step checks your role before it does anything, using the
// chaincode rules in rules.go. The API:
//
//   POST /api/login                        { "username": "maker", "password": "maker123" }
//   POST /api/logout
//   GET  /api/me
//   GET  /api/health
//   POST /api/documents/upload            (maker, form field "file" — PDF, max 10 MB)
//   GET  /api/documents                   (latest version of each document)
//   GET  /api/documents/{id}              (?version=2 for an older version)
//   GET  /api/documents/{id}/file         (view the PDF back)
//   POST /api/documents/{id}/sign         (signer)
//   POST /api/documents/{id}/approve      (approver)
//   POST /api/documents/{id}/reject       (approver, { "reason": "..." })
//   POST /api/documents/{id}/new-version  (maker, form field "file" — only from REJECTED)
//   GET  /api/documents/{id}/verify       (result: valid / changed / not found)
//   GET  /api/documents/{id}/history
//   GET  /api/documents/{id}/qr           (a QR-code PNG, like a supermarket code)
//
// The web page (index.html) is built into the server, so the
// backend serves the demo itself. There is no browser-only mode:
// this prototype always runs with the Go backend.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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

// getDoc finds a document by id, latest version unless ?version=N is given.
func getDoc(r *http.Request, id string) (Document, bool) {
	v := 0
	if vs := r.URL.Query().Get("version"); vs != "" {
		if n, err := strconv.Atoi(vs); err == nil {
			v = n
		}
	}
	if v > 0 {
		d, ok := apiStore.Docs[docKey(id, v)]
		return d, ok
	}
	return apiStore.Latest(id)
}

// saveUpload reads a PDF from a multipart form and stores it.
// It returns the bytes and the file name.
func saveUpload(r *http.Request) ([]byte, string, error) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		return nil, "", fmt.Errorf("could not read upload: %s", err.Error())
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return nil, "", fmt.Errorf("no file — choose a file first")
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("that file is empty")
	}
	if !isPDF(data, hdr.Filename) {
		return nil, "", fmt.Errorf("only PDF files are accepted — this one is not a PDF")
	}
	return data, hdr.Filename, nil
}

// isPDF checks the file looks like a PDF: .pdf name and %PDF at the start.
func isPDF(data []byte, name string) bool {
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		return false
	}
	return len(data) >= 4 && string(data[:4]) == "%PDF"
}

// storeUpload writes the file bytes to data/uploads/ for one document version.
func storeUpload(d Document, data []byte) error {
	if err := os.MkdirAll(filepath.Join("data", "uploads"), 0755); err != nil {
		return err
	}
	return os.WriteFile(uploadedPath(d), data, 0644)
}

func serve() {
	// Make sure keys and certificates exist, so signing works.
	for _, name := range []string{"maker", "signer", "approver", "verifier"} {
		if _, err := os.Stat("keys/" + name + ".pem"); err != nil {
			_ = MakeKeys(name)
			_ = MakeCertificate(name)
		}
	}
	// Make sure the sample PDF exists, for the "use the sample" button.
	if _, err := os.Stat("sample.pdf"); err != nil {
		_ = WriteSamplePDF("sample.pdf")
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

	mux.HandleFunc("/sample.pdf", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "sample.pdf")
	})

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "docsign-mini"})
	})

	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		var in struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, "bad JSON")
			return
		}
		role, err := Login(in.Username, in.Password)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, err.Error())
			return
		}
		token := NewSession(in.Username, role)
		setSessionCookie(w, token)
		writeJSON(w, http.StatusOK, map[string]string{"user": in.Username, "role": role})
	})

	mux.HandleFunc("/api/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		EndSession(r)
		clearSessionCookie(w)
		writeJSON(w, http.StatusOK, map[string]string{"status": "logged out"})
	})

	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		s, ok := requireLogin(w, r)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"user": s.User, "role": s.Role})
	})

	mux.HandleFunc("/api/documents", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if _, ok := requireLogin(w, r); !ok {
			return
		}
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, map[string]any{"documents": apiStore.LatestDocs(), "blocks": apiStore.Chain.Blocks})
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, "use GET")
	})

	// Upload a real PDF file from the web UI. Maker only.
	// POST /api/documents/upload, form field "file" (max 10 MB).
	// The file is saved under data/uploads/, its SHA-256 hash is
	// registered, and only the hash goes on the ledger.
	mux.HandleFunc("/api/documents/upload", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		s, ok := requireRole(w, r, RoleMaker)
		if !ok {
			return
		}
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST with a file")
			return
		}
		if err := CheckUpload(s.Role); err != nil {
			writeErr(w, http.StatusForbidden, err.Error())
			return
		}
		data, name, err := saveUpload(r)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		id := apiStore.NextDocID()
		doc := NewDocument(id, 1, name, HashBytes(data), s.User)
		doc.Size = int64(len(data))
		doc.Type = "application/pdf"
		if err := storeUpload(doc, data); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		apiStore.Docs[docKey(id, 1)] = doc
		apiStore.Chain.Add(id, 1, doc.Hash, "", "UPLOAD", StatusUploaded)
		_ = apiStore.Save()
		writeJSON(w, http.StatusCreated, doc)
	})

	mux.HandleFunc("/api/documents/{id}", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if _, ok := requireLogin(w, r); !ok {
			return
		}
		id := r.PathValue("id")
		doc, ok := getDoc(r, id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no document " + id, "result": "not found"})
			return
		}
		writeJSON(w, http.StatusOK, doc)
	})

	mux.HandleFunc("/api/documents/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if _, ok := requireLogin(w, r); !ok {
			return
		}
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "use GET")
			return
		}
		doc, ok := getDoc(r, r.PathValue("id"))
		if !ok {
			writeErr(w, http.StatusNotFound, "no document "+r.PathValue("id"))
			return
		}
		data, err := os.ReadFile(uploadedPath(doc))
		if err != nil {
			writeErr(w, http.StatusNotFound, "no stored file for "+doc.ID)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="`+doc.File+`"`)
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/documents/{id}/qr", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if _, ok := requireLogin(w, r); !ok {
			return
		}
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, "use GET")
			return
		}
		doc, ok := getDoc(r, r.PathValue("id"))
		if !ok {
			writeErr(w, http.StatusNotFound, "no document "+r.PathValue("id"))
			return
		}
		if doc.SignatureR == "" {
			writeErr(w, http.StatusBadRequest, "document is not signed yet")
			return
		}
		png, err := QRBytes(doc)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	})

	mux.HandleFunc("/api/documents/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if _, ok := requireLogin(w, r); !ok {
			return
		}
		id := r.PathValue("id")
		doc, ok := getDoc(r, id)
		if !ok {
			writeErr(w, http.StatusNotFound, "no document "+id)
			return
		}
		events := []Block{}
		for _, b := range apiStore.Chain.Blocks {
			if b.DocID == id {
				events = append(events, b)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"document": doc, "history": events})
	})

	mux.HandleFunc("/api/documents/{id}/verify", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		if _, ok := requireLogin(w, r); !ok {
			return
		}
		id := r.PathValue("id")
		doc, ok := getDoc(r, id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"result": "not found", "valid": false, "reason": "no document " + id})
			return
		}
		res := VerifyDocument(apiStore, doc)
		writeJSON(w, http.StatusOK, map[string]any{
			"document": doc, "valid": res.Valid, "result": res.Result, "reason": res.Reason,
			"qr_text": VerificationText(doc),
		})
	})

	// Sign, approve and reject: one handler, three actions.
	// The role checks live in rules.go — the server never trusts the UI.
	mux.HandleFunc("/api/documents/{id}/sign", func(w http.ResponseWriter, r *http.Request) {
		handleStep(w, r, "sign")
	})
	mux.HandleFunc("/api/documents/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		handleStep(w, r, "approve")
	})
	mux.HandleFunc("/api/documents/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
		handleStep(w, r, "reject")
	})

	// A corrected document is a new version. Maker only, and only
	// from a REJECTED document.
	mux.HandleFunc("/api/documents/{id}/new-version", func(w http.ResponseWriter, r *http.Request) {
		apiMu.Lock()
		defer apiMu.Unlock()
		s, ok := requireRole(w, r, RoleMaker)
		if !ok {
			return
		}
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "use POST with a file")
			return
		}
		id := r.PathValue("id")
		latest, ok := apiStore.Latest(id)
		if !ok {
			writeErr(w, http.StatusNotFound, "no document "+id)
			return
		}
		if err := CheckNewVersion(&latest, s.Role); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		data, name, err := saveUpload(r)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		version := latest.Version + 1
		doc := NewDocument(id, version, name, HashBytes(data), s.User)
		doc.Size = int64(len(data))
		doc.Type = "application/pdf"
		if err := storeUpload(doc, data); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		apiStore.Docs[docKey(id, version)] = doc
		apiStore.Chain.Add(id, version, doc.Hash, "", "UPLOAD", StatusUploaded)
		_ = apiStore.Save()
		writeJSON(w, http.StatusCreated, doc)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("CBE Firma prototype running on http://localhost:" + port)
	fmt.Println("Log in as maker / signer / approver / verifier to try it.")
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		fail(err)
	}
}

// handleStep runs one workflow step: sign, approve or reject.
// It checks the session role first, then the chaincode rules.
func handleStep(w http.ResponseWriter, r *http.Request, action string) {
	apiMu.Lock()
	defer apiMu.Unlock()
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	// Which role may do this step?
	role := RoleSigner
	if action != "sign" {
		role = RoleApprover
	}
	s, ok := requireRole(w, r, role)
	if !ok {
		return
	}
	id := r.PathValue("id")
	doc, ok := apiStore.Latest(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "no document "+id)
		return
	}
	switch action {
	case "sign":
		priv, err := LoadPrivateKey(s.User)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := CheckCertificate(s.User); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rSig, sSig, err := SignHash(priv, doc.Hash)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		certID, err := CertID(s.User)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := SignDocument(&doc, s.User, s.Role, rSig, sSig, certID); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		doc.Timestamp, doc.TimestampHash = TrustedTimestamp(doc.Hash)
		apiStore.Docs[docKey(id, doc.Version)] = doc
		apiStore.Chain.Add(id, doc.Version, doc.Hash, certID, "SIGN", StatusSigned)
	case "approve":
		if err := ApproveDocument(&doc, s.User, s.Role); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		apiStore.Docs[docKey(id, doc.Version)] = doc
		apiStore.Chain.Add(id, doc.Version, doc.Hash, doc.CertID, "APPROVE", StatusApproved)
	case "reject":
		var in struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if err := RejectDocument(&doc, s.User, s.Role, in.Reason); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		apiStore.Docs[docKey(id, doc.Version)] = doc
		apiStore.Chain.Add(id, doc.Version, doc.Hash, doc.CertID, "REJECT", StatusRejected)
	}
	_ = apiStore.Save()
	writeJSON(w, http.StatusOK, doc)
}
