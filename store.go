package main

// store.go — saving and loading. The real system keeps the PDF
// off-chain and only the hash on-chain. We do the same, in small:
// the document file stays where it is, and data/ledger.json keeps
// the chain and the document list. It is plain JSON so you can open
// it and read it yourself.

import (
	"encoding/json"
	"os"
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
