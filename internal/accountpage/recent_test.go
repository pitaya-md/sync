package accountpage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/stretchr/testify/assert"
)

type oneSession struct {
	SessionRepository
	session domain.AccountSession
}

func (s oneSession) Get(context.Context, string) (*domain.AccountSession, error) {
	return &s.session, nil
}

func TestKeysNeedARecentSignIn(t *testing.T) {
	for age, status := range map[time.Duration]int{time.Minute: http.StatusOK, 2 * time.Hour: http.StatusUnauthorized} {
		created := time.Now().Add(-age)
		sessions := oneSession{session: domain.AccountSession{
			UserID: uuid.New(), Email: "lia@example.com", CreatedAt: created, ExpiresAt: created.Add(domain.RememberedAccountSessionTTL),
		}}
		h := NewHandler(HandlerDeps{Service: NewService(Deps{Sessions: sessions})})
		req := httptest.NewRequest(http.MethodGet, "/account/web/me/keys", nil)
		req.AddCookie(&http.Cookie{Name: plainCookie, Value: "token"})
		rec := httptest.NewRecorder()
		h.RequireRecentSession(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })).ServeHTTP(rec, req)
		assert.Equal(t, status, rec.Code, age)
		if status != http.StatusOK {
			assert.Contains(t, rec.Body.String(), "session_not_recent")
		}
	}
}

func TestBrowserNames(t *testing.T) {
	for userAgent, name := range map[string]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15":                  "Safari, macOS",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":          "Edge, Windows",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/140.0 Mobile/15E148 Safari/604.1": "Chrome, iPhone",
		"curl/8.0": "",
	} {
		assert.Equal(t, name, browserName(userAgent))
	}
}
