package runner

import (
	"context"
	"fmt"

	"github.com/Eilen6316/workstave/internal/procgroup"
	"github.com/Eilen6316/workstave/internal/store"
)

// RecoverOnStart observes persisted OS identities before the Store reconciles unfinished Runs.
// A matching live process retains its unfinished Run. The stdio adapters cannot reattach, so
// this observation keeps conflicting dispatch blocked without claiming communication resumed.
func RecoverOnStart(ctx context.Context, db *store.DB) (store.Recovery, error) {
	runs, err := db.UnfinishedRuns(ctx)
	if err != nil {
		return store.Recovery{}, err
	}
	var live []store.Run
	var inspectionErrors []string
	for _, run := range runs {
		if run.Dispatch == store.DispatchPending || !run.ProcessID.Valid || run.ProcessStartTime == "" {
			continue
		}
		alive, err := procgroup.Alive(int(run.ProcessID.Int64), run.ProcessStartTime)
		if err != nil {
			inspectionErrors = append(inspectionErrors, fmt.Sprintf("Run %q process inspection: %v", run.ID, err))
		} else if alive {
			live = append(live, run)
		}
	}
	recovered, err := db.RecoverOnStart(ctx, live...)
	recovered.ProcessErrors = inspectionErrors
	return recovered, err
}
