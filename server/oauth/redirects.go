package oauth

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

// CheckRedirectURI accepts the redirect URIs a client may register: https,
// http to a loopback address (RFC 8252 §7.3), and a private-use scheme named
// like a reversed domain (RFC 8252 §7.1), such as dev.dvjn.vitals:/oauth.
func CheckRedirectURI(raw string) error {
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Scheme == "":
		return errors.New("must be an absolute URI")
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return errors.New("must not have a fragment")
	case u.User != nil:
		return errors.New("must not hold a user name or password")
	}
	switch u.Scheme {
	case "https":
		if u.Host == "" {
			return errors.New("must name a host")
		}
	case "http":
		if !loopback(u) {
			return errors.New("http is for loopback addresses only; use https")
		}
	default:
		if !strings.Contains(u.Scheme, ".") {
			return errors.New("a private-use scheme must be a reversed domain name, such as com.example.app")
		}
	}
	return nil
}

// MatchRedirectURI finds the registered URI a request's redirect URI
// matches: the same string, or for loopback http any port (RFC 8252 §7.3).
func MatchRedirectURI(registered []string, given string) bool {
	g, err := url.Parse(given)
	if err != nil {
		return false
	}
	for _, r := range registered {
		if r == given {
			return true
		}
		u, err := url.Parse(r)
		if err != nil || !loopback(u) || !loopback(g) {
			continue
		}
		if u.Hostname() == g.Hostname() && u.Path == g.Path && u.RawQuery == g.RawQuery {
			return true
		}
	}
	return false
}

// RedirectTarget is where a redirect URI leads, as a person reads it: its
// host for http and https, else its scheme.
func RedirectTarget(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		return u.Host
	}
	return u.Scheme + ":"
}

func loopback(u *url.URL) bool {
	if u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
