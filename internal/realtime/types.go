package realtime

import (
	"context"

	"github.com/google/uuid"
)

type StreamGuard func(ctx context.Context, vaultID, userID uuid.UUID) error

type CollabMessage struct {
	ClientID string
	Frame    *Outbound
}

func (m CollabMessage) size() int {
	if m.Frame == nil {
		return 0
	}
	return len(m.Frame.msg.Data)
}
