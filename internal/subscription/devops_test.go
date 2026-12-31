package subscription_test

import (
	"context"

	"github.com/pitaya-md/sync/internal/devops"
)

type recordingDevOpsNotifier struct {
	events []devops.Event
	err    error
}

func (n *recordingDevOpsNotifier) Notify(_ context.Context, event devops.Event) error {
	n.events = append(n.events, event)
	return n.err
}
