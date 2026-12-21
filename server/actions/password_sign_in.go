package actions

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/services"
)

// PasswordSignInVariable is the environment variable that sets whether
// people may sign in with a password.
const PasswordSignInVariable = "AUTH_PASSWORDS"

const passwordSignInKey = "auth.passwords"

// PasswordSignIn is whether people may sign in with a password, which an
// instance admin may turn off once SSO is configured. It comes from the
// environment when set there, else from the instance's settings, else on.
type PasswordSignIn struct {
	// Setting is the instance's choice.
	Setting bool
	// LockedBy is the environment variable that sets it, if it does.
	LockedBy string
	// SSO is whether the instance's provider is configured.
	SSO bool
}

// On is whether passwords sign people in. Without a provider they stay on
// whatever the setting, so the instance never locks everyone out.
func (p *PasswordSignIn) On() bool {
	return p.Setting || !p.SSO
}

// LoadPasswordSignIn reads the setting as it stands now.
func LoadPasswordSignIn(ctx context.Context) (*PasswordSignIn, error) {
	sso, err := LoadInstanceSSO(ctx)
	if err != nil {
		return nil, err
	}
	p := &PasswordSignIn{Setting: true, SSO: sso.Configured()}
	if env := services.From(ctx).PasswordSignIn; env != nil {
		p.Setting, p.LockedBy = *env, PasswordSignInVariable
		return p, nil
	}

	values, err := db.Select[string](ctx, "select value from instance_settings where key = ?", passwordSignInKey)
	if err != nil {
		return nil, err
	}
	if len(values) > 0 {
		p.Setting, _ = strconv.ParseBool(values[0])
	}
	return p, nil
}

// SavePasswordSignIn stores the instance's choice.
func SavePasswordSignIn(ctx context.Context, on bool) error {
	now := date.Now(ctx)
	_, err := db.Table("instance_settings").Upsert(ctx,
		[]db.Values{{"key": passwordSignInKey, "value": strconv.FormatBool(on), "created_at": now, "updated_at": now}},
		[]string{"key"}, []string{"value", "updated_at"})
	return err
}
