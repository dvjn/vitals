// Package oauth is the app's OAuth 2.1 authorization server. Apps register
// themselves (RFC 7591), a person approves an app for some scopes once, and
// the app trades a code, bound to a PKCE challenge, for a short-lived access
// token and a refresh token that turns over each time it's used. Codes and
// tokens are stored as SHA-256 hashes.
package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	// ScopeRead reads a person's records, as MCP clients do.
	ScopeRead = "health:read"
	// ScopeWrite adds records to a person's warehouse, as the sync API does.
	ScopeWrite = "health:write"

	CodeTTL    = 5 * time.Minute
	AccessTTL  = time.Hour
	RefreshTTL = 60 * 24 * time.Hour
)

// Scope is a scope a client can ask for, with what it gives in words.
type Scope struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Scopes is every scope, in the order they're shown.
var Scopes = []Scope{
	{ScopeRead, "Read your health records"},
	{ScopeWrite, "Add health records"},
}

// ScopeNames is the names of Scopes.
func ScopeNames() []string {
	names := make([]string, len(Scopes))
	for i, s := range Scopes {
		names[i] = s.Name
	}
	return names
}

// ParseScopes reads a space-separated scope parameter into known scopes in
// the order Scopes has them. No scope at all asks for ScopeRead.
func ParseScopes(param string) ([]string, error) {
	asked := strings.Fields(param)
	if len(asked) == 0 {
		return []string{ScopeRead}, nil
	}
	for _, s := range asked {
		if !slices.Contains(ScopeNames(), s) {
			return nil, &Error{Code: "invalid_scope", Description: fmt.Sprintf("Unknown scope %q.", s)}
		}
	}
	var out []string
	for _, s := range ScopeNames() {
		if slices.Contains(asked, s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// Covers reports whether granted holds every scope of wanted.
func Covers(granted, wanted []string) bool {
	for _, s := range wanted {
		if !slices.Contains(granted, s) {
			return false
		}
	}
	return true
}

// Union is the scopes of both, in the order Scopes has them.
func Union(a, b []string) []string {
	var out []string
	for _, s := range ScopeNames() {
		if slices.Contains(a, s) || slices.Contains(b, s) {
			out = append(out, s)
		}
	}
	return out
}

// Error is an OAuth error response: a code from the specifications and a
// description for the developer of the client.
type Error struct {
	Code        string `json:"error"`
	Description string `json:"error_description,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Description }

// Status is the HTTP status the token endpoint answers the error with.
func (e *Error) Status() int {
	if e.Code == "invalid_client" {
		return http.StatusUnauthorized
	}
	return http.StatusBadRequest
}

func invalidGrant(description string) *Error {
	return &Error{Code: "invalid_grant", Description: description}
}

// secret is a new random value for a code or token, URL safe.
func secret() string {
	return rand.Text() + rand.Text()
}

// rand32 is 32 random hex digits, for an identifier.
func rand32() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// hashOf is how a code or token is stored and looked up.
func hashOf(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// verifies reports whether a PKCE code verifier matches an S256 challenge.
func verifies(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:]) == challenge
}
