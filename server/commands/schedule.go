package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/archives"
	"app/jobs"
	"app/oauth"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("fail-interrupted-imports", archives.FailInterrupted).EveryFiveMinutes()
	s.Call("queue-lost-imports", jobs.QueueLostImports).EveryMinute()
	s.Call("prune-expired-oauth-tokens", oauth.PruneExpired).Hourly()
	s.Call("queue-connection-syncs", jobs.QueueConnectionSyncs).Hourly()
	s.Call("queue-measures", jobs.QueueMeasures).EveryMinute()
}
