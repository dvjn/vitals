package connectionlinks

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"
	"golang.org/x/oauth2"

	"app/connections"
	"app/connections/providers"
	"app/jobs"
	"app/models"
)

const pendingKey = "connection_link"

const linkLifetime = 10 * time.Minute

type pendingLink struct {
	Provider  string    `json:"provider"`
	State     string    `json:"state"`
	Verifier  string    `json:"verifier"`
	ReturnTo  string    `json:"return_to"`
	StartedAt time.Time `json:"started_at"`
}

// The results linking sends back, as ?result=.
const (
	resultConnected = "connected"
	resultNotLinked = "not_linked"
	resultDenied    = "denied"
	resultFailed    = "failed"
	// The provider's API isn't enabled for the server: linking again won't
	// help until it is.
	resultNotEnabled = "not_enabled"
)

// Create starts linking the person's account at a provider: it sends them
// to the provider's consent screen, with state and PKCE, and remembers where
// to send them back (?return_to=, the Connections page or the Android app).
func Create(r *web.Request) *web.Response {
	provider := providers.Find(r.PathValue("provider"))
	if provider == nil || provider.OAuth(r) == nil {
		return web.Abort(http.StatusNotFound)
	}
	returnTo := r.URL.Query().Get("return_to")
	if returnTo == "" {
		returnTo = connections.WebReturnTo
	}
	if returnTo != connections.WebReturnTo && returnTo != connections.AppReturnTo {
		return web.Abort(http.StatusBadRequest)
	}

	link := pendingLink{
		Provider:  provider.ID(),
		State:     rand.Text(),
		Verifier:  oauth2.GenerateVerifier(),
		ReturnTo:  returnTo,
		StartedAt: date.Now(r),
	}
	r.Session().Put(pendingKey, link)
	options := append([]oauth2.AuthCodeOption{oauth2.S256ChallengeOption(link.Verifier)}, provider.AuthOptions()...)
	return web.Redirect(provider.OAuth(r).AuthCodeURL(link.State, options...))
}

// Store is the provider's callback: it checks the link this session started,
// keeps the tokens on the person's connection, checks the account with the
// provider, queues its first sync, and sends the person back with the
// result.
func Store(r *web.Request) *web.Response {
	provider := providers.Find(r.PathValue("provider"))
	if provider == nil || provider.OAuth(r) == nil {
		return web.Abort(http.StatusNotFound)
	}
	pending, ok := r.Session().Value[pendingLink](pendingKey)
	query := r.URL.Query()
	if !ok || pending.Provider != provider.ID() ||
		subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(pending.State)) != 1 {
		return web.Abort(http.StatusBadRequest)
	}
	r.Session().Forget(pendingKey)
	back := func(result string) *web.Response {
		return web.Redirect(withResult(pending.ReturnTo, provider.ID(), result))
	}

	if age := date.Now(r).Sub(pending.StartedAt); age < 0 || age >= linkLifetime {
		return back(resultFailed)
	}
	if query.Get("error") == "access_denied" {
		return back(resultDenied)
	}
	if query.Has("error") || query.Get("code") == "" {
		return back(resultFailed)
	}

	ctx := connections.WithHTTPClient(r)
	token, err := provider.OAuth(r).Exchange(ctx, query.Get("code"), oauth2.VerifierOption(pending.Verifier))
	if err != nil {
		slog.WarnContext(r, "connection link failed", "provider", provider.ID(), "error", err)
		return back(resultFailed)
	}

	// Held as not linked until the provider says whose account it is; a
	// sync checks again.
	user := models.CurrentUser(r)
	conn, err := connections.Link(r, user.ID, provider, token, "", models.ConnectionNotLinked)
	if err != nil {
		return web.Fail(err)
	}
	id, err := provider.Identify(r, connections.NewTokens(conn, provider.OAuth(r)))
	switch {
	case errors.Is(err, connections.ErrNotLinked):
		return back(resultNotLinked)
	case errors.Is(err, connections.ErrNotEnabled):
		slog.WarnContext(r, "connection identity check failed", "provider", provider.ID(), "error", err)
		if err := model.Update(r, conn, db.Values{"last_error": connections.NotEnabled(provider)}); err != nil {
			return web.Fail(err)
		}
		return back(resultNotEnabled)
	case err != nil:
		slog.WarnContext(r, "connection identity check failed", "provider", provider.ID(), "error", err)
		return back(resultFailed)
	}
	if conn, err = connections.Link(r, user.ID, provider, token, id, models.ConnectionConnected); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.SyncConnection{ConnectionID: conn.ID}); err != nil {
		return web.Fail(err)
	}
	return back(resultConnected)
}

func withResult(target, provider, result string) string {
	u, err := url.Parse(target)
	if err != nil {
		return target
	}
	q := u.Query()
	q.Set("provider", provider)
	q.Set("result", result)
	u.RawQuery = q.Encode()
	return u.String()
}
