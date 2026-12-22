package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":                     "testing",
			"APP_URL":                     "http://localhost:8000",
			"APP_DEBUG":                   "true",
			"BCRYPT_ROUNDS":               "4",
			"BROADCAST_CONNECTION":        "discard",
			"CACHE_STORE":                 "memory",
			"FEATURE_STORE":               "memory",
			"GOOGLE_HEALTH_CLIENT_ID":     "",
			"GOOGLE_HEALTH_CLIENT_SECRET": "",
			"INERTIA_SSR":                 "false",
			"MAIL_MAILER":                 "log",
			"OIDC_AUTO_PROVISION":         "",
			"OIDC_CLIENT_ID":              "",
			"OIDC_CLIENT_SECRET":          "",
			"OIDC_ISSUER":                 "",
			"OIDC_REDIRECT_URI":           "",
			"OTEL_SDK_DISABLED":           "true",
			"QUEUE_CONNECTION":            "sync",
			"SEARCH_ENGINE":               "database",
			"SESSION_DRIVER":              "memory",
			"SMS_SENDER":                  "log",
			"WORKFLOW_STORE":              "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
