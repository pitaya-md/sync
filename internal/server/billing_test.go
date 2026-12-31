package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"testing"
	"time"

	"github.com/pitaya-md/sync/internal/subscription"
	"github.com/pitaya-md/sync/internal/subscription/stripetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const plansPage = siteOrigin + "/pricing"

type billingSite struct {
	*stackClient
	stripe *stripetest.Server
	page   map[string]string
}

func newBillingSite(t *testing.T) *billingSite {
	t.Helper()
	fake := stripetest.NewServer("https://stripe.test", "whsec_free", 1234, "brl")
	remote := httptest.NewServer(fake)
	t.Cleanup(remote.Close)
	c := newStackWithStripe(t, subscriptionEnv(map[string]string{
		"PITAYA_SERVER_PUBLIC_URL": "https://sync.example.com", "PITAYA_SERVER_SITE_URL": siteOrigin,
	}), subscription.NewClientAt(remote.URL, "sk_test_free", "price_free"))
	c.session("payer@example.com")
	return &billingSite{stackClient: c, stripe: fake, page: from(siteOrigin, signInToPage(t, c, "payer@example.com", "password123"))}
}

func (s *billingSite) billing(method, route string) subscription.BillingResponse {
	s.t.Helper()
	rec := s.do(method, "/account/web"+route, nil, s.page)
	require.Equal(s.t, http.StatusOK, rec.Code, rec.Body.String())
	var out subscription.BillingResponse
	require.NoError(s.t, json.NewDecoder(rec.Body).Decode(&out))
	return out
}

func (s *billingSite) subscribe() (subscriptionID, intentID string) {
	s.t.Helper()
	rec := s.json(http.MethodPost, "/account/web/billing/checkout", map[string]string{"return_url": plansPage}, s.page)
	require.Equal(s.t, http.StatusOK, rec.Code, rec.Body.String())
	var out subscription.CreateCheckoutResponse
	require.NoError(s.t, json.NewDecoder(rec.Body).Decode(&out))
	return s.stripe.Pay(path.Base(out.CheckoutURL))
}

func (s *billingSite) webhook(event stripetest.Event) {
	s.t.Helper()
	rec := s.do(http.MethodPost, "/webhooks/stripe", bytes.NewReader(event.Body), map[string]string{"Stripe-Signature": event.Signature})
	require.Equal(s.t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestWebsiteSubscribesAndReturnsBeforeTheWebhook(t *testing.T) {
	s := newBillingSite(t)
	assert.Equal(t, subscription.BillingResponse{Plan: "free", Status: "none", CanSubscribe: true}, s.billing(http.MethodGet, "/billing"))
	id, _ := s.subscribe()

	active := s.billing(http.MethodPost, "/billing/refresh")
	assert.Equal(t, "dragon", active.Plan)
	assert.True(t, active.CanManage)
	assert.False(t, active.CanSubscribe)
	assert.Equal(t, int64(1234), active.Amount)
	assert.Equal(t, "brl", active.Currency)
	assert.Equal(t, "month", active.Interval)
	assert.NotEmpty(t, active.RenewsAt)
	assert.Equal(t, active, s.billing(http.MethodGet, "/billing"))
	assert.Contains(t, s.do(http.MethodGet, "/account/web/usage", nil, s.page).Body.String(), `"plan":"dragon"`)

	event := s.stripe.Event("customer.subscription.created", id, nil)
	s.webhook(event)
	s.webhook(event)
	assert.Equal(t, active, s.billing(http.MethodGet, "/billing"))

	again := s.json(http.MethodPost, "/account/web/billing/checkout", map[string]string{"return_url": plansPage}, s.page)
	assert.Equal(t, http.StatusConflict, again.Code)

	s.stripe.Change(id, map[string]any{"cancel_at_period_end": true})
	ending := s.billing(http.MethodGet, "/billing")
	assert.Equal(t, "dragon", ending.Plan)
	assert.Empty(t, ending.RenewsAt)
	assert.Equal(t, active.RenewsAt, ending.EndsAt)

	s.stripe.Change(id, map[string]any{"cancel_at_period_end": false, "cancel_at": time.Now().Add(time.Hour).Unix()})
	assert.NotEmpty(t, s.billing(http.MethodGet, "/billing").EndsAt)
}

func TestAPaymentThatFailedLeadsToThePortalAndNotToAnotherCheckout(t *testing.T) {
	for status, plan := range map[string]string{"past_due": "dragon", "unpaid": "free", "paused": "free"} {
		t.Run(status, func(t *testing.T) {
			s := newBillingSite(t)
			id, _ := s.subscribe()
			s.billing(http.MethodPost, "/billing/refresh")
			s.stripe.Change(id, map[string]any{"status": status})
			s.webhook(s.stripe.Event("customer.subscription.updated", id, nil))

			billing := s.billing(http.MethodGet, "/billing")
			assert.Equal(t, plan, billing.Plan)
			assert.True(t, billing.PaymentProblem)
			assert.True(t, billing.CanManage)
			assert.False(t, billing.CanSubscribe)
			rec := s.json(http.MethodPost, "/account/web/billing/portal", map[string]string{"action": "invoices", "return_url": plansPage}, s.page)
			assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		})
	}
}

func TestPortalOpensTheAskedPageAndReturnsOnlyToTheSite(t *testing.T) {
	s := newBillingSite(t)
	open := func(action, address string) *httptest.ResponseRecorder {
		return s.json(http.MethodPost, "/account/web/billing/portal", map[string]string{"action": action, "return_url": address}, s.page)
	}
	assert.Equal(t, http.StatusPaymentRequired, open("card", plansPage).Code)
	id, _ := s.subscribe()
	s.billing(http.MethodPost, "/billing/refresh")

	for action, flow := range map[string]string{"card": "payment_method_update", "invoices": "", "cancel": "subscription_cancel"} {
		rec := open(action, plansPage)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "https://stripe.test/portal/")
		call, sent := s.stripe.LastRequest()
		assert.Equal(t, "POST /v1/billing_portal/sessions", call)
		assert.Equal(t, flow, sent.Get("flow_data[type]"), action)
		assert.Equal(t, plansPage, sent.Get("return_url"))
		if action == "cancel" {
			assert.Equal(t, id, sent.Get("flow_data[subscription_cancel][subscription]"))
		}
	}
	assert.Equal(t, http.StatusBadRequest, open("card", "https://example.com.evil.test/").Code)
	assert.Equal(t, http.StatusBadRequest, open("other", plansPage).Code)
}

func TestMoneyPaidBackEndsOnlyWhatItPaidFor(t *testing.T) {
	refunded, partly := map[string]any{"refunded": true}, map[string]any{"refunded": false}
	disputed, inquiry := map[string]any{"status": "needs_response"}, map[string]any{"status": "warning_needs_response"}
	for name, test := range map[string]struct {
		kind   string
		fields map[string]any
		renew  bool
		plan   string
	}{
		"whole refund":        {kind: "charge.refunded", fields: refunded, plan: "free"},
		"part of the money":   {kind: "charge.refunded", fields: partly, plan: "dragon"},
		"refund of old month": {kind: "charge.refunded", fields: refunded, renew: true, plan: "dragon"},
		"dispute":             {kind: "charge.dispute.created", fields: disputed, plan: "free"},
		"inquiry":             {kind: "charge.dispute.created", fields: inquiry, plan: "dragon"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newBillingSite(t)
			id, intent := s.subscribe()
			s.billing(http.MethodPost, "/billing/refresh")
			if test.renew {
				s.stripe.Renew(id)
			}
			event := s.stripe.PaidBackEvent(test.kind, intent, test.fields)
			s.webhook(event)
			s.webhook(event)
			billing := s.billing(http.MethodGet, "/billing")
			assert.Equal(t, test.plan, billing.Plan)
			assert.Equal(t, test.plan == "free", billing.CanSubscribe)
		})
	}
}

func TestANewCardAlsoPaysTheSubscription(t *testing.T) {
	s := newBillingSite(t)
	id, _ := s.subscribe()
	s.billing(http.MethodPost, "/billing/refresh")
	customer := s.stripe.Object(id)["customer"].(string)
	before := s.stripe.Object(id)["default_payment_method"]
	card := s.stripe.ChangeCard(customer)

	s.webhook(s.stripe.Event("customer.updated", customer, map[string]any{"email": "old@example.com"}))
	assert.Equal(t, before, s.stripe.Object(id)["default_payment_method"])
	s.webhook(s.stripe.Event("customer.updated", customer, map[string]any{"invoice_settings": map[string]any{"default_payment_method": before}}))
	assert.Equal(t, card, s.stripe.Object(id)["default_payment_method"])
}

func TestBillingNeedsTheSessionOfTheSite(t *testing.T) {
	s := newBillingSite(t)
	elsewhere := map[string]string{}
	for key, value := range s.page {
		elsewhere[key] = value
	}
	elsewhere["Origin"] = "https://example.com.evil.test"
	other := map[string]string{}
	for key, value := range s.page {
		other[key] = value
	}
	other["X-Account-ID"] = "6b1f2f0a-0f3f-4d1c-9a63-5a4f3a2b1c0d"
	for _, route := range []string{"/billing/checkout", "/billing/portal", "/billing/refresh"} {
		assert.Equal(t, http.StatusForbidden, s.json(http.MethodPost, "/account/web"+route, map[string]string{}, elsewhere).Code, route)
		assert.Equal(t, http.StatusConflict, s.json(http.MethodPost, "/account/web"+route, map[string]string{}, other).Code, route)
	}
	assert.Equal(t, http.StatusUnauthorized, s.do(http.MethodGet, "/account/web/billing", nil, map[string]string{"Origin": siteOrigin, "Sec-Fetch-Site": "same-site"}).Code)
}
