package httpx

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/middleware"
)

type TokenValidator interface {
	ValidateAccessToken(token string) (*Claims, error)
}

type contextKey string

const (
	contextKeyAuthClaims     contextKey = "auth_claims"
	contextKeyDeviceID       contextKey = "device_id"
	contextKeyAccountSession contextKey = "account_session"
)

func AuthMiddleware(tokens TokenValidator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				WriteError(w, http.StatusUnauthorized, "missing authorization header")
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
				WriteError(w, http.StatusUnauthorized, "invalid authorization header format")
				return
			}

			claims, err := tokens.ValidateAccessToken(parts[1])
			if err != nil {
				WriteErrorWithCode(w, http.StatusUnauthorized, "invalid or expired token", "token_invalid")
				return
			}

			ctx := context.WithValue(r.Context(), contextKeyAuthClaims, claims)
			middleware.NoteUser(ctx, claims.UserID.String())
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func DeviceMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deviceIDStr := r.Header.Get("X-Device-ID")
		if deviceIDStr == "" {
			WriteError(w, http.StatusBadRequest, "missing X-Device-ID header")
			return
		}

		deviceID, err := uuid.Parse(deviceIDStr)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid X-Device-ID header")
			return
		}

		if claims := ClaimsFromContext(r.Context()); claims == nil || claims.DeviceID != deviceID {
			WriteErrorWithCode(w, http.StatusUnauthorized, "device does not match access token", "device_mismatch")
			return
		}

		ctx := context.WithValue(r.Context(), contextKeyDeviceID, deviceID)
		middleware.NoteDevice(ctx, deviceID.String())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func WithAccountSession(ctx context.Context, session *domain.AccountSession) context.Context {
	ctx = context.WithValue(ctx, contextKeyAuthClaims, &Claims{UserID: session.UserID, Email: session.Email, DeviceID: session.DeviceID})
	middleware.NoteUser(ctx, session.UserID.String())
	ctx = context.WithValue(ctx, contextKeyAccountSession, session.TokenHash)
	return context.WithValue(ctx, contextKeyDeviceID, session.DeviceID)
}

func AccountSessionHash(ctx context.Context) string {
	hash, _ := ctx.Value(contextKeyAccountSession).(string)
	return hash
}

func ClaimsFromContext(ctx context.Context) *Claims {
	claims, _ := ctx.Value(contextKeyAuthClaims).(*Claims)
	return claims
}

func DeviceID(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(contextKeyDeviceID).(uuid.UUID)
	return id
}
