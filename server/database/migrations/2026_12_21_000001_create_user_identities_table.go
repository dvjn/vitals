package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// An account as an OpenID Connect provider knows it, by the provider's issuer
// and its subject for the person.
func createUserIdentitiesTable(ctx context.Context) error {
	return schema.Create(ctx, "user_identities", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("issuer")
		table.String("subject")
		table.Timestamps()
		table.Unique("issuer", "subject")
		table.Index("user_id")
	})
}
