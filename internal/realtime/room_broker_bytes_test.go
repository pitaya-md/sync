package realtime

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBroker_DisconnectsPeerOverByteBudget(t *testing.T) {
	b := NewRoomBroker(10, 1024)
	vaultID := uuid.New()
	ch := make(chan CollabMessage, 100)
	_, err := b.Join(vaultID, "doc.md", "slow", ch)
	require.NoError(t, err)

	for range 4 {
		b.BroadcastFrame(vaultID, "doc.md", "sender", updateFrame(make([]byte, 400)))
	}

	received := 0
	for open := true; open; {
		select {
		case _, open = <-ch:
			if open {
				received++
			}
		case <-time.After(time.Second):
			t.Fatal("a peer holding more than the byte budget must be disconnected")
		}
	}
	assert.Equal(t, 2, received)
}

func TestBroker_ByteBudgetFreesWhenPeerReads(t *testing.T) {
	b := NewRoomBroker(10, 1024)
	vaultID := uuid.New()
	ch := make(chan CollabMessage, 100)
	_, err := b.Join(vaultID, "doc.md", "reader", ch)
	require.NoError(t, err)

	for range 10 {
		b.BroadcastFrame(vaultID, "doc.md", "sender", updateFrame(make([]byte, 400)))
		b.Release(vaultID, "doc.md", "reader", <-ch)
	}

	b.BroadcastFrame(vaultID, "doc.md", "sender", updateFrame(make([]byte, 400)))
	select {
	case <-ch:
	default:
		t.Fatal("a peer that keeps up must stay connected")
	}
}
