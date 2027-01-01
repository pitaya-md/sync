package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/rs/zerolog"
	stripe "github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/webhook"
)

type SubscriptionInvalidator interface {
	Invalidate(userID uuid.UUID)
}

type UsageReader interface {
	Usage(ctx context.Context, userID uuid.UUID) (UsageResponse, error)
}

type Handler struct {
	uc          *Service
	webhook     WebhookSecurity
	invalidator SubscriptionInvalidator
	plans       *PlanBook
	usage       UsageReader
}

type WebhookSecurity struct {
	StripeWebhookSecret string
}

func NewHandler(uc *Service, webhook WebhookSecurity, invalidator SubscriptionInvalidator, plans *PlanBook, usage UsageReader) *Handler {
	return &Handler{uc: uc, webhook: webhook, invalidator: invalidator, plans: plans, usage: usage}
}

type CreateCheckoutRequest struct {
	ReturnURL     string `json:"return_url"`
	CompletionURL string `json:"completion_url"`
}

type CreateCheckoutResponse struct {
	CheckoutURL string `json:"checkout_url"`
}

func (h *Handler) CreateCheckout(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateCheckoutRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}

	output, err := h.uc.CreateCheckout(r.Context(), CreateCheckoutInput{
		UserID:        claims.UserID,
		ReturnURL:     req.ReturnURL,
		CompletionURL: req.CompletionURL,
	})
	if err != nil {
		handleSubscriptionError(r.Context(), w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, CreateCheckoutResponse{CheckoutURL: output.CheckoutURL})
}

type StatusResponse struct {
	Status               string `json:"status"`
	Entitled             bool   `json:"entitled"`
	Plan                 string `json:"plan,omitempty"`
	CurrentPeriodStart   string `json:"current_period_start,omitempty"`
	CurrentPeriodEnd     string `json:"current_period_end,omitempty"`
	EntitlementExpiresAt string `json:"entitlement_expires_at,omitempty"`
	BillingCycle         string `json:"billing_cycle,omitempty"`
	PlanProductID        string `json:"plan_product_id,omitempty"`
}

type UsageResponse struct {
	Plan              string `json:"plan"`
	StorageUsedBytes  int64  `json:"storage_used_bytes"`
	StorageLimitBytes int64  `json:"storage_limit_bytes"`
	VaultsOwned       int    `json:"vaults_owned"`
	VaultsLimit       int    `json:"vaults_limit"`
	Devices           int    `json:"devices"`
	DevicesLimit      int    `json:"devices_limit"`
}

func (h *Handler) GetStatus(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	sub, err := h.uc.GetStatus(r.Context(), claims.UserID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		handleSubscriptionError(r.Context(), w, err)
		return
	}
	resp := StatusOf(sub, err)
	if h.plans != nil {
		plan, _, planErr := h.plans.Resolve(r.Context(), claims.UserID)
		if planErr != nil {
			handleSubscriptionError(r.Context(), w, planErr)
			return
		}
		resp.Plan = plan
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) GetUsage(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if h.usage == nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	usage, err := h.usage.Usage(r.Context(), claims.UserID)
	if err != nil {
		handleSubscriptionError(r.Context(), w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, usage)
}

func (h *Handler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid webhook payload")
		return
	}
	event, err := h.webhook.ConstructEvent(r, rawBody)
	if err != nil {
		if isStripeSignatureError(err) {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized webhook")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid webhook payload")
		return
	}

	input, handled, err := stripeEventToUsecaseInput(event)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid webhook payload")
		return
	}
	if !handled {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}

	output, err := h.uc.HandleWebhook(r.Context(), input)
	if err != nil {
		zerolog.Ctx(r.Context()).Error().Err(err).Str("event_id", input.EventID).Msg("stripe webhook failed")
		httpx.WriteInternalError(w)
		return
	}
	if output.UserID != uuid.Nil && h.invalidator != nil {
		h.invalidator.Invalidate(output.UserID)
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s WebhookSecurity) ConstructEvent(r *http.Request, rawBody []byte) (stripe.Event, error) {
	secret := strings.TrimSpace(s.StripeWebhookSecret)
	if secret == "" {
		return stripe.Event{}, webhook.ErrNotSigned
	}
	return webhook.ConstructEventWithOptions(
		rawBody,
		r.Header.Get("Stripe-Signature"),
		secret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true},
	)
}

func isStripeSignatureError(err error) bool {
	if errors.Is(err, webhook.ErrNotSigned) || errors.Is(err, webhook.ErrNoValidSignature) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "signature")
}

func stripeEventToUsecaseInput(event stripe.Event) (SubscriptionWebhookInput, bool, error) {
	if event.ID == "" || event.Type == "" {
		return SubscriptionWebhookInput{}, false, domain.ErrInvalidInput
	}
	switch event.Type {
	case "checkout.session.completed":
		return checkoutSessionEventToUsecaseInput(event)
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		return subscriptionEventToUsecaseInput(event)
	case "customer.updated":
		return customerEventToUsecaseInput(event)
	case "charge.refunded":
		return refundEventToUsecaseInput(event)
	case "charge.dispute.created":
		return disputeEventToUsecaseInput(event)
	default:
		return SubscriptionWebhookInput{}, false, nil
	}
}

func checkoutSessionEventToUsecaseInput(event stripe.Event) (SubscriptionWebhookInput, bool, error) {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
		return SubscriptionWebhookInput{}, false, err
	}
	input := SubscriptionWebhookInput{
		EventID:                event.ID,
		Event:                  string(event.Type),
		ExternalCheckoutID:     session.ID,
		ExternalID:             firstNonEmpty(session.ClientReferenceID, session.Metadata["subscription_id"]),
		ExternalCustomerID:     stripeCustomerID(session.Customer),
		ExternalSubscriptionID: stripeSubscriptionID(session.Subscription),
		OccurredAt:             stripeEventTime(event),
	}
	if input.ExternalSubscriptionID == "" && input.ExternalCheckoutID == "" && input.ExternalID == "" && input.ExternalCustomerID == "" {
		return SubscriptionWebhookInput{}, false, domain.ErrInvalidInput
	}
	return input, true, nil
}

func subscriptionEventToUsecaseInput(event stripe.Event) (SubscriptionWebhookInput, bool, error) {
	var subscription stripe.Subscription
	if err := json.Unmarshal(event.Data.Raw, &subscription); err != nil {
		return SubscriptionWebhookInput{}, false, err
	}
	if subscription.ID == "" {
		return SubscriptionWebhookInput{}, false, domain.ErrInvalidInput
	}
	return SubscriptionWebhookInput{
		EventID:                event.ID,
		Event:                  string(event.Type),
		ExternalSubscriptionID: subscription.ID,
		ExternalID:             subscription.Metadata["subscription_id"],
		ExternalCustomerID:     stripeCustomerID(subscription.Customer),
		OccurredAt:             stripeEventTime(event),
	}, true, nil
}

func customerEventToUsecaseInput(event stripe.Event) (SubscriptionWebhookInput, bool, error) {
	changed, _ := event.Data.PreviousAttributes["invoice_settings"].(map[string]any)
	if _, cardChanged := changed["default_payment_method"]; !cardChanged {
		return SubscriptionWebhookInput{}, false, nil
	}
	var customer stripe.Customer
	if err := json.Unmarshal(event.Data.Raw, &customer); err != nil {
		return SubscriptionWebhookInput{}, false, err
	}
	if customer.ID == "" {
		return SubscriptionWebhookInput{}, false, domain.ErrInvalidInput
	}
	return SubscriptionWebhookInput{
		EventID: event.ID, Event: string(event.Type), ExternalCustomerID: customer.ID, CardChanged: true, OccurredAt: stripeEventTime(event),
	}, true, nil
}

func refundEventToUsecaseInput(event stripe.Event) (SubscriptionWebhookInput, bool, error) {
	var charge stripe.Charge
	if err := json.Unmarshal(event.Data.Raw, &charge); err != nil {
		return SubscriptionWebhookInput{}, false, err
	}
	if !charge.Refunded {
		return SubscriptionWebhookInput{}, false, nil
	}
	return paidBackInput(event, charge.PaymentIntent)
}

func disputeEventToUsecaseInput(event stripe.Event) (SubscriptionWebhookInput, bool, error) {
	var dispute stripe.Dispute
	if err := json.Unmarshal(event.Data.Raw, &dispute); err != nil {
		return SubscriptionWebhookInput{}, false, err
	}
	if strings.HasPrefix(string(dispute.Status), "warning_") {
		return SubscriptionWebhookInput{}, false, nil
	}
	return paidBackInput(event, dispute.PaymentIntent)
}

func paidBackInput(event stripe.Event, intent *stripe.PaymentIntent) (SubscriptionWebhookInput, bool, error) {
	if intent == nil || intent.ID == "" {
		return SubscriptionWebhookInput{}, false, nil
	}
	return SubscriptionWebhookInput{
		EventID: event.ID, Event: string(event.Type), PaidBackIntentID: intent.ID, OccurredAt: stripeEventTime(event),
	}, true, nil
}

func stripeEventTime(event stripe.Event) time.Time {
	return stripeUnixTime(event.Created)
}

func stripeUnixTime(value int64) time.Time {
	if value <= 0 {
		return time.Time{}
	}
	return time.Unix(value, 0).UTC()
}

func stripeCustomerID(customer *stripe.Customer) string {
	if customer == nil {
		return ""
	}
	return customer.ID
}

func stripeSubscriptionID(subscription *stripe.Subscription) string {
	if subscription == nil {
		return ""
	}
	return subscription.ID
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func handleSubscriptionError(ctx context.Context, w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, domain.ErrAlreadySubscribed):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "already subscribed", "already_subscribed")
	case errors.Is(err, domain.ErrSubscriptionRequired):
		httpx.WriteErrorWithCode(w, http.StatusPaymentRequired, "subscription required", "subscription_required")
	case errors.Is(err, domain.ErrSubscriptionExpired):
		httpx.WriteErrorWithCode(w, http.StatusPaymentRequired, "subscription expired", "subscription_expired")
	default:
		zerolog.Ctx(ctx).Error().Err(err).Msg("subscription request failed")
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}

func StatusOf(sub *domain.Subscription, err error) StatusResponse {
	if err != nil || sub == nil {
		return StatusResponse{Status: "none", Entitled: false}
	}
	resp := StatusResponse{
		Status:        string(sub.Status),
		Entitled:      sub.IsActive(),
		BillingCycle:  sub.BillingCycle,
		PlanProductID: sub.PlanProductID,
	}
	if !sub.CurrentPeriodStart.IsZero() {
		resp.CurrentPeriodStart = sub.CurrentPeriodStart.Format(time.RFC3339)
	}
	if !sub.CurrentPeriodEnd.IsZero() {
		resp.CurrentPeriodEnd = sub.CurrentPeriodEnd.Format(time.RFC3339)
	}
	if !sub.EntitlementExpiresAt.IsZero() {
		resp.EntitlementExpiresAt = sub.EntitlementExpiresAt.Format(time.RFC3339)
	}
	return resp
}
