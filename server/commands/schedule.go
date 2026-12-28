package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/archives"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("fail-interrupted-imports", archives.FailInterrupted).EveryFiveMinutes()
}
