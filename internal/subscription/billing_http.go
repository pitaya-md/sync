package subscription

import (
	"net/http"
	"time"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type BillingResponse struct {
	Plan           string `json:"plan"`
	Status         string `json:"status"`
	CanSubscribe   bool   `json:"can_subscribe"`
	CanManage      bool   `json:"can_manage"`
	PaymentProblem bool   `json:"payment_problem"`
	Amount         int64  `json:"amount,omitempty"`
	Currency       string `json:"currency,omitempty"`
	Interval       string `json:"interval,omitempty"`
	IntervalCount  int64  `json:"interval_count,omitempty"`
	RenewsAt       string `json:"renews_at,omitempty"`
	EndsAt         string `json:"ends_at,omitempty"`
	DetailsMissing bool   `json:"details_missing,omitempty"`
}

type PortalRequest struct {
	Action    string `json:"action" enum:"card,invoices,cancel"`
	ReturnURL string `json:"return_url"`
}

type PortalResponse struct {
	PortalURL string `json:"portal_url"`
}

func (h *Handler) GetBilling(w http.ResponseWriter, r *http.Request) {
	billing, err := h.uc.Billing(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	h.writeBilling(w, r, billing, err)
}

func (h *Handler) RefreshBilling(w http.ResponseWriter, r *http.Request) {
	userID := httpx.ClaimsFromContext(r.Context()).UserID
	billing, err := h.uc.RefreshBilling(r.Context(), userID)
	if err == nil && h.invalidator != nil {
		h.invalidator.Invalidate(userID)
	}
	h.writeBilling(w, r, billing, err)
}

func (h *Handler) OpenPortal(w http.ResponseWriter, r *http.Request) {
	var req PortalRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	address, err := h.uc.OpenPortal(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, PortalAction(req.Action), req.ReturnURL)
	if err != nil {
		handleSubscriptionError(r.Context(), w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, PortalResponse{PortalURL: address})
}

func (h *Handler) writeBilling(w http.ResponseWriter, r *http.Request, billing *Billing, err error) {
	if err != nil {
		handleSubscriptionError(r.Context(), w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, billing.response(time.Now()))
}

func (b *Billing) response(now time.Time) BillingResponse {
	if b.Stored == nil {
		return BillingResponse{Plan: PlanFree, Status: "none", CanSubscribe: true}
	}
	resp := BillingResponse{Plan: PlanFree, Status: string(b.Stored.Status), CanManage: b.Stored.ExternalSubscriptionID != ""}
	if b.Stored.IsActiveAt(now) {
		resp.Plan = PlanDragon
	}
	if b.Stripe == nil {
		resp.DetailsMissing = b.Stored.ExternalSubscriptionID != ""
		resp.CanSubscribe = !resp.DetailsMissing || b.Stored.Status == domain.SubscriptionStatusCancelled
		if !resp.CanManage {
			resp.Status = "none"
		}
		return resp
	}
	resp.Status = b.Stripe.Status
	resp.CanSubscribe = b.Stripe.Ended()
	resp.PaymentProblem = b.Stripe.PaymentProblem()
	if b.Stripe.Ended() {
		return resp
	}
	resp.Amount, resp.Currency = b.Stripe.Amount, b.Stripe.Currency
	resp.Interval, resp.IntervalCount = b.Stripe.Interval, b.Stripe.IntervalCount
	if !b.Stripe.EndsAt.IsZero() {
		resp.EndsAt = b.Stripe.EndsAt.Format(time.RFC3339)
	} else if b.Stripe.GrantsAccess() {
		resp.RenewsAt = b.Stripe.PeriodEnd.Format(time.RFC3339)
	}
	return resp
}
