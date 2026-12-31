package server

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/agent"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/file"
	"github.com/pitaya-md/sync/internal/platform/feature"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
)

type agentGate struct {
	agents  *agent.Service
	enabled bool
	limiter *agentLimiter
}

func newAgentGate(agents *agent.Service, enabled bool) *agentGate {
	return &agentGate{agents: agents, enabled: enabled, limiter: newAgentLimiter()}
}

func (g *agentGate) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := httpx.ClaimsFromContext(r.Context())
		if claims == nil || !claims.Agent {
			next.ServeHTTP(w, r)
			return
		}
		if g == nil || !g.enabled || g.agents == nil {
			feature.Disabled(w, r)
			return
		}
		route := agent.RouteFor(r.Method, r.URL.Path)
		if !route.Allowed {
			httpx.WriteErrorWithCode(w, http.StatusForbidden, "agent token is not allowed on this route", "agent_not_allowed")
			return
		}
		if r.URL.Query().Get("version") != "" || r.URL.Query().Get("include_deleted") == "true" {
			httpx.WriteErrorWithCode(w, http.StatusForbidden, "agent token is not allowed on this route", "agent_not_allowed")
			return
		}
		vaultID, err := uuid.Parse(route.VaultID)
		if err != nil {
			httpx.WriteErrorWithCode(w, http.StatusForbidden, "agent token is not allowed on this route", "agent_not_allowed")
			return
		}
		access, err := g.agents.Lookup(r.Context(), claims.DeviceID)
		if err != nil || access.VaultID != vaultID || access.CreatedBy != claims.UserID {
			httpx.WriteErrorWithCode(w, http.StatusUnauthorized, "invalid or expired token", "token_invalid")
			return
		}
		if route.Edits && access.Mode != domain.AgentModeEdit {
			httpx.WriteErrorWithCode(w, http.StatusForbidden, "agent token is not allowed on this route", "agent_not_allowed")
			return
		}
		if route.Writes {
			if allowed, wait := g.limiter.allow(access.ID, r.Method, time.Now()); !allowed {
				middleware.WriteLimited(w, http.StatusTooManyRequests, "rate_limited", "rate limited", wait)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(file.WithAgentAccess(r.Context(), *access)))
	})
}
