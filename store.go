package main

// store.go — saving and loading. The deck says the PDF stays in
// secure off-chain storage and only the hash goes on the ledger.
// We do the same, in small: the PDF file stays under data/uploads/,
// and data/ledger.json keeps the chain and the document list.
// It is plain JSON so you can open it and read it yourself.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

const ledgerFile = "data/ledger.json"

// Store is everything we save to disk.
type Store struct {
	Chain Chain               `json:"chain"`
	Docs  map[string]Document `json:"docs"`
}

// NewStore starts empty.
func NewStore() *Store {
	return &Store{Docs: map[string]Document{}}
}

// docKey is how one version of one document is stored: "DOC-001#1".
func docKey(id string, version int) string {
	return fmt.Sprintf("%s#%d", id, version)
}

// Load reads data/ledger.json, or starts empty if there is no file yet.
func Load() (*Store, error) {
	data, err := os.ReadFile(ledgerFile)
	if err != nil {
		if os.IsNotExist(err) {
			return NewStore(), nil
		}
		return nil, err
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.Docs == nil {
		s.Docs = map[string]Document{}
	}
	return &s, nil
}

// Save writes the store back to data/ledger.json.
// It makes the data/ folder first, for the same fresh-clone reason as keys/.
func (s *Store) Save() error {
	if err := os.MkdirAll("data", 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ledgerFile, data, 0644)
}

// NextDocID is the next free document ID: DOC-001, DOC-002, ...
func (s *Store) NextDocID() string {
	seen := map[string]bool{}
	for _, d := range s.Docs {
		seen[d.ID] = true
	}
	n := 1
	for {
		id := fmt.Sprintf("DOC-%03d", n)
		if !seen[id] {
			return id
		}
		n++
	}
}

// LatestVersion returns the highest version number saved for one document,
// or 0 if the document does not exist.
func (s *Store) LatestVersion(id string) int {
	latest := 0
	for _, d := range s.Docs {
		if d.ID == id && d.Version > latest {
			latest = d.Version
		}
	}
	return latest
}

// Latest returns the newest version of a document, or false if there is none.
func (s *Store) Latest(id string) (Document, bool) {
	v := s.LatestVersion(id)
	if v == 0 {
		return Document{}, false
	}
	d, ok := s.Docs[docKey(id, v)]
	return d, ok
}

// LatestDocs returns the newest version of every document, in ID order.
func (s *Store) LatestDocs() []Document {
	latest := map[string]Document{}
	for _, d := range s.Docs {
		if cur, ok := latest[d.ID]; !ok || d.Version > cur.Version {
			latest[d.ID] = d
		}
	}
	ids := []string{}
	for id := range latest {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []Document{}
	for _, id := range ids {
		out = append(out, latest[id])
	}
	return out
}
