package subscription

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[apidocs.Body[createCheckoutRequest], apidocs.Body[createCheckoutResponse]](api, apidocs.Op(http.MethodPost, "/subscription/v1/checkout", "createCheckout", "Subscription", "Create a Stripe Checkout session", true, http.StatusOK, 400, 401, 404, 409, 413, 429, 500))
	apidocs.Document[struct{}, apidocs.Body[StatusResponse]](api, apidocs.Op(http.MethodGet, "/subscription/v1/status", "getSubscriptionStatus", "Subscription", "Get the subscription status", true, http.StatusOK, 400, 401, 429, 500))
	apidocs.Document[struct{}, apidocs.Body[UsageResponse]](api, apidocs.Op(http.MethodGet, "/subscription/v1/usage", "getSubscriptionUsage", "Subscription", "Get plan usage and limits", true, http.StatusOK, 400, 401, 429, 500))

	webhook := apidocs.Op(http.MethodPost, "/webhooks/stripe", "stripeWebhook", "Webhooks", "Stripe webhook receiver", false, http.StatusOK, 400, 401, 404, 429, 500)
	webhook.Parameters = []*huma.Param{{
		Name:     "Stripe-Signature",
		In:       "header",
		Required: true,
		Schema:   &huma.Schema{Type: "string"},
	}}
	webhook.RequestBody = &huma.RequestBody{
		Required: true,
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: &huma.Schema{Type: "object"}},
		},
	}
	apidocs.Document[struct{}, apidocs.Body[httpx.StatusPayload]](api, webhook)
}
