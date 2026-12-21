package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Settings an instance admin changes while the instance runs, such as its
// SSO. The environment sets the same settings and wins.
func createInstanceSettingsTable(ctx context.Context) error {
	return schema.Create(ctx, "instance_settings", func(table *schema.Blueprint) {
		table.ID()
		table.String("key")
		table.Text("value")
		table.Timestamps()
		table.Unique("key")
	})
}
