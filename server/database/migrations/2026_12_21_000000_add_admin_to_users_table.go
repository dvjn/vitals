package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// An instance admin manages the instance's users and its SSO. An account
// made by SSO, or by an admin without a password, has none.
func addAdminToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Boolean("is_admin").Default(false)
		table.String("password").Nullable().Change()
	})
}
