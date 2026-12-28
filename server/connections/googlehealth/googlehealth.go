// Package googlehealth syncs a person's data from the Google Health API
// (health.googleapis.com/v4) into the raw store, by polling: each data
// type's full history once, read back in windows, then its trailing days on
// every sync, since the API can't list what changed since a time.
package googlehealth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"golang.org/x/oauth2"

	"app/connections"
	"app/services"
)

// ID names the provider, and is the source its records are stored under.
const ID = "google_health"

// The read scopes of the data types it syncs.
const (
	scopeActivity = "https://www.googleapis.com/auth/googlehealth.activity_and_fitness.readonly"
	scopeMetrics  = "https://www.googleapis.com/auth/googlehealth.health_metrics_and_measurements.readonly"
	scopeSleep    = "https://www.googleapis.com/auth/googlehealth.sleep.readonly"
)

// Scopes is what linking asks for.
var Scopes = []string{scopeActivity, scopeMetrics, scopeSleep}

type Provider struct{}

func (Provider) ID() string   { return ID }
func (Provider) Name() string { return "Google Health" }

func (Provider) OAuth(ctx context.Context) *oauth2.Config {
	env := services.From(ctx).GoogleHealth
	if env.ClientID == "" || env.ClientSecret == "" {
		return nil
	}
	return &oauth2.Config{
		ClientID:     env.ClientID,
		ClientSecret: env.ClientSecret,
		RedirectURL:  connections.CallbackURL(ctx, ID),
		Scopes:       Scopes,
		Endpoint:     oauth2.Endpoint{AuthURL: env.AuthURL, TokenURL: env.TokenURL, AuthStyle: oauth2.AuthStyleInParams},
	}
}

// AuthOptions ask for a refresh token, and for consent every time, since
// Google sends a refresh token only with consent.
func (Provider) AuthOptions() []oauth2.AuthCodeOption {
	return []oauth2.AuthCodeOption{oauth2.AccessTypeOffline, oauth2.ApprovalForce}
}

// Identify reads the person's Google Health user ID (users.getIdentity). An
// account that hasn't signed in to the Google Health app gets
// ACCOUNT_NOT_LINKED.
func (Provider) Identify(ctx context.Context, tokens *connections.Tokens) (string, error) {
	var identity struct {
		HealthUserID string `json:"healthUserId"`
	}
	if err := newAPI(ctx, tokens).get(ctx, "/v4/users/me/identity", nil, &identity); err != nil {
		return "", err
	}
	if identity.HealthUserID == "" {
		return "", errors.New("google health: the identity has no healthUserId")
	}
	return identity.HealthUserID, nil
}

func (Provider) Revoke(ctx context.Context, token string) error {
	res, err := httpclient.Form(url.Values{"token": {token}}).
		Timeout(10*time.Second).
		Post(ctx, services.From(ctx).GoogleHealth.RevokeURL)
	if err != nil {
		return err
	}
	return res.EnsureSuccessful()
}

// api calls the Google Health API with a connection's tokens, a request at a
// time at the pace an unverified app gets, backing off when told to slow
// down.
type api struct {
	base    string
	tokens  *connections.Tokens
	pace    time.Duration
	backoff time.Duration
	last    time.Time
	// stop, when set, ends a sync's waits and further requests once closed.
	stop <-chan struct{}
}

func newAPI(ctx context.Context, tokens *connections.Tokens) *api {
	env := services.From(ctx).GoogleHealth
	return &api{base: strings.TrimRight(env.APIURL, "/"), tokens: tokens, pace: env.Pace, backoff: env.Backoff}
}

const attempts = 6

// apiError is the API's error body (google.rpc.Status).
type apiError struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

// refusal is an answer of the API that isn't a success.
type refusal struct {
	Status  int
	Path    string
	Message string
}

func (e *refusal) Error() string {
	return fmt.Sprintf("Google Health answered %d for %s: %s", e.Status, e.Path, e.Message)
}

// get reads a JSON resource into into. It retries 429, 503 and 504 with
// exponential backoff and jitter, at least as long as Retry-After asks, and
// refreshes the access token once on a 401.
func (a *api) get(ctx context.Context, path string, query url.Values, into any) error {
	refreshed := false
	for attempt := 0; ; attempt++ {
		if err := a.wait(ctx); err != nil {
			return err
		}
		token, err := a.tokens.Access(ctx)
		if err != nil {
			return err
		}
		res, err := httpclient.Token(token).AcceptJSON().Query(query).Timeout(time.Minute).Get(ctx, a.base+path)
		if err != nil {
			return err
		}
		switch {
		case res.Successful():
			return json.Unmarshal(res.Body, into)
		case res.Status == http.StatusUnauthorized && !refreshed:
			refreshed = true
			if _, err := a.tokens.Refresh(ctx); err != nil {
				return err
			}
			continue
		case slices.Contains([]int{http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusGatewayTimeout}, res.Status) && attempt+1 < attempts:
			if err := a.sleep(ctx, a.retryAfter(res, attempt)); err != nil {
				return err
			}
			continue
		}

		var body apiError
		_ = json.Unmarshal(res.Body, &body)
		for _, d := range body.Error.Details {
			switch d.Reason {
			case "ACCOUNT_NOT_LINKED":
				return connections.ErrNotLinked
			case "SERVICE_DISABLED":
				return connections.ErrNotEnabled
			}
		}
		if res.Status == http.StatusUnauthorized {
			return connections.ErrRelink
		}
		message := body.Error.Message
		if message == "" {
			message = http.StatusText(res.Status)
		}
		return &refusal{Status: res.Status, Path: path, Message: message}
	}
}

func (a *api) retryAfter(res *httpclient.Response, attempt int) time.Duration {
	wait := a.backoff << attempt
	wait += time.Duration(rand.Int64N(int64(wait/2) + 1))
	if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && time.Duration(seconds)*time.Second > wait {
		wait = time.Duration(seconds) * time.Second
	}
	return wait
}

func (a *api) wait(ctx context.Context) error {
	now := date.Now(ctx)
	if next := a.last.Add(a.pace); next.After(now) {
		if err := a.sleep(ctx, next.Sub(now)); err != nil {
			return err
		}
	}
	a.last = date.Now(ctx)
	return nil
}

func (a *api) sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-a.stop:
		return connections.ErrStopped
	case <-timer.C:
		return nil
	}
}
