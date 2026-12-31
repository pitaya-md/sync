package realtime

import (
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/lifecycle"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
)

type AccountSSEHandler struct {
	broker    *EventBroker
	ping      time.Duration
	lifecycle *lifecycle.Lifecycle
	revoked   func(*httpx.Claims) bool
}

type AccountSSEDeps struct {
	Broker    *EventBroker
	Lifecycle *lifecycle.Lifecycle
	Ping      time.Duration
	Revoked   func(*httpx.Claims) bool
}

func NewAccountSSEHandler(d AccountSSEDeps) *AccountSSEHandler {
	if d.Ping <= 0 {
		d.Ping = 30 * time.Second
	}
	if d.Lifecycle == nil {
		d.Lifecycle = lifecycle.New()
	}
	return &AccountSSEHandler{broker: d.Broker, ping: d.Ping, lifecycle: d.Lifecycle, revoked: d.Revoked}
}

func (h *AccountSSEHandler) Events(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	claims := httpx.ClaimsFromContext(ctx)
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}
	if h.lifecycle.Draining() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "server is shutting down")
		return
	}
	done := h.lifecycle.TrackStream()
	defer done()

	clientID := uuid.NewString()
	ch, err := h.broker.Subscribe(ctx, claims.UserID, clientID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	telemetry.SSEOpened()
	reason := "client"
	defer func() {
		h.broker.Unsubscribe(claims.UserID, clientID)
		telemetry.SSEClosed(ctx, reason)
	}()

	w = startStream(w, flusher)
	pingTicker := time.NewTicker(h.ping)
	defer pingTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.lifecycle.Done():
			reason = "shutdown"
			return
		case event, open := <-ch:
			if !open {
				reason = "slow"
				return
			}
			writeSSEEvent(w, event)
		case <-pingTicker.C:
			if h.revoked != nil && h.revoked(claims) {
				reason = "revoked"
				return
			}
			fmt.Fprintf(w, "event: ping\ndata: {}\n\n")
		}
		flusher.Flush()
	}
}
