package jobs

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/queue"

	"app/measures"
)

// ReadMeasures reads the days of a person's records that changed into
// measures, until none is left or its time is up. The scheduler queues it
// again while any is.
type ReadMeasures struct {
	UserID int64
}

// readFor is how long one run reads for.
const readFor = 3 * time.Minute

func (ReadMeasures) JobName() string { return "measures.read" }

// Records stored while it runs are read by the run itself, or by the next.
// The lock lasts little longer than a run, so a killed worker holds up the
// next only that long.
func (ReadMeasures) JobOptions() queue.Options {
	return queue.Options{Timeout: readFor + time.Minute, UniqueFor: readFor + time.Minute, Tries: 1}
}

func (j ReadMeasures) UniqueID() string { return strconv.FormatInt(j.UserID, 10) }

func (j ReadMeasures) Handle(ctx context.Context) error {
	return measures.ReadStale(ctx, j.UserID, readFor)
}

// QueueMeasures queues reading the records of each person with days left to
// read, or read by an earlier version of the map.
func QueueMeasures(ctx context.Context) error {
	people, err := measures.Waiting(ctx)
	if err != nil {
		return err
	}
	for _, id := range people {
		if _, err := queue.Dispatch(ctx, ReadMeasures{UserID: id}); err != nil {
			return err
		}
	}
	return nil
}
