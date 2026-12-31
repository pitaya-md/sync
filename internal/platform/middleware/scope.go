package middleware

import (
	"context"
	"sync"
)

type requestScopeKey struct{}

type requestScope struct {
	mu       sync.Mutex
	userID   string
	deviceID string
}

func withRequestScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, requestScopeKey{}, &requestScope{})
}

func NoteUser(ctx context.Context, userID string) {
	scope, _ := ctx.Value(requestScopeKey{}).(*requestScope)
	if scope == nil || userID == "" {
		return
	}
	scope.mu.Lock()
	scope.userID = userID
	scope.mu.Unlock()
}

func NoteDevice(ctx context.Context, deviceID string) {
	scope, _ := ctx.Value(requestScopeKey{}).(*requestScope)
	if scope == nil || deviceID == "" {
		return
	}
	scope.mu.Lock()
	scope.deviceID = deviceID
	scope.mu.Unlock()
}

func requestIdentity(ctx context.Context) (string, string) {
	scope, _ := ctx.Value(requestScopeKey{}).(*requestScope)
	if scope == nil {
		return "", ""
	}
	scope.mu.Lock()
	defer scope.mu.Unlock()
	return scope.userID, scope.deviceID
}
