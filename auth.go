package main

// auth.go — login for the prototype.
//
// The deck says: each user is assigned an individual account, and
// shared accounts are not permitted. So this prototype has one demo
// account per role — maker, signer, approver, verifier — each with
// its own password. These are DEMO passwords, written here only so
// the prototype can be tried. A real system would store passwords
// safely and let each person choose their own.
//
// A login gives you a session token (a random string) kept in a
// cookie. Every step checks the session and the role before it
// does anything — the role checks live in rules.go.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Roles, in the deck's own words.
const (
	RoleMaker    = "maker"
	RoleSigner   = "signer"
	RoleApprover = "approver"
	RoleVerifier = "verifier"
)

// demoUsers is the list of demo accounts: username -> password and role.
// Demo passwords only. Change them before any real use.
var demoUsers = map[string]struct {
	Password string
	Role     string
}{
	"maker":    {Password: "maker123", Role: RoleMaker},
	"signer":   {Password: "signer123", Role: RoleSigner},
	"approver": {Password: "approver123", Role: RoleApprover},
	"verifier": {Password: "verifier123", Role: RoleVerifier},
}

// Login checks a username and password and returns the user's role.
func Login(username, password string) (string, error) {
	u, ok := demoUsers[username]
	if !ok || u.Password != password {
		return "", errors.New("wrong username or password")
	}
	return u.Role, nil
}

// RoleOf returns the role of a demo account name, or "" if there is none.
func RoleOf(username string) string {
	if u, ok := demoUsers[username]; ok {
		return u.Role
	}
	return ""
}

// Session is one logged-in user. Sessions last 8 hours.
type Session struct {
	User    string
	Role    string
	Expires time.Time
}

var (
	sessions   = map[string]Session{}
	sessionsMu sync.Mutex
)

// NewSession makes a random token for a user and remembers it.
func NewSession(user, role string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	sessionsMu.Lock()
	sessions[token] = Session{User: user, Role: role, Expires: time.Now().Add(8 * time.Hour)}
	sessionsMu.Unlock()
	return token
}

// SessionFrom reads the session cookie from a request.
// It returns false if there is no session or it has expired.
func SessionFrom(r *http.Request) (Session, bool) {
	c, err := r.Cookie("firma_session")
	if err != nil {
		return Session{}, false
	}
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	s, ok := sessions[c.Value]
	if !ok || time.Now().After(s.Expires) {
		delete(sessions, c.Value)
		return Session{}, false
	}
	return s, true
}

// EndSession forgets one session token.
func EndSession(r *http.Request) {
	c, err := r.Cookie("firma_session")
	if err != nil {
		return
	}
	sessionsMu.Lock()
	delete(sessions, c.Value)
	sessionsMu.Unlock()
}

// setSessionCookie puts the token in the browser as a cookie.
func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "firma_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   8 * 60 * 60,
	})
}

// clearSessionCookie removes the cookie from the browser.
func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:   "firma_session",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
}

// requireLogin is a small helper for handlers: it returns the session,
// or writes "log in first" and returns false.
func requireLogin(w http.ResponseWriter, r *http.Request) (Session, bool) {
	s, ok := SessionFrom(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "log in first")
		return Session{}, false
	}
	return s, true
}

// requireRole checks the session AND that the role is one of the allowed ones.
func requireRole(w http.ResponseWriter, r *http.Request, roles ...string) (Session, bool) {
	s, ok := requireLogin(w, r)
	if !ok {
		return Session{}, false
	}
	for _, role := range roles {
		if s.Role == role {
			return s, true
		}
	}
	writeErr(w, http.StatusForbidden, fmt.Sprintf("your role is %s — this step needs %s", s.Role, roles[0]))
	return Session{}, false
}
