package middleware

import (
	"net/http"

	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/rs/zerolog/log"
)

func rejectLimit(r *http.Request, reason string) {
	telemetry.LimitRejection(r.Context(), reason)
	telemetry.AttachTrace(r.Context(), log.Warn()).
		Str("reason", reason).
		Str("route", routePattern(r)).
		Str("client_ip", ClientIPFrom(r)).
		Msg("request limited")
}
