package subscription

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/devops"
	"github.com/pitaya-md/sync/internal/domain"
)

func newPendingSubscription(userID uuid.UUID, planProduct string, now time.Time) *domain.Subscription {
	return &domain.Subscription{
		ID:            uuid.New(),
		UserID:        userID,
		Status:        domain.SubscriptionStatusPending,
		PlanProductID: planProduct,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func (s *Service) HandleWebhook(ctx context.Context, input SubscriptionWebhookInput) (*SubscriptionWebhookOutput, error) {
	if strings.TrimSpace(input.EventID) == "" || strings.TrimSpace(input.Event) == "" {
		return nil, domain.ErrInvalidInput
	}

	var paidBack *PaidInvoice
	if input.PaidBackIntentID != "" {
		invoice, err := s.gateway.InvoicePaidBy(ctx, input.PaidBackIntentID)
		if errors.Is(err, domain.ErrNotFound) {
			return &SubscriptionWebhookOutput{Processed: true}, s.recordEvent(ctx, input)
		}
		if err != nil {
			return nil, err
		}
		paidBack = invoice
		input.ExternalSubscriptionID = invoice.SubscriptionID
	}

	found, err := s.findSubscriptionForWebhook(ctx, input)
	if errors.Is(err, domain.ErrNotFound) {
		return &SubscriptionWebhookOutput{Processed: true}, s.recordEvent(ctx, input)
	}
	if err != nil {
		return nil, err
	}
	unlock := s.lockUser(found.UserID)
	defer unlock()

	var before, after domain.Subscription
	err = s.runInTx(ctx, func(ctx context.Context) error {
		sub, err := s.subs.GetForUpdate(ctx, found.ID)
		if err != nil {
			return err
		}
		before = *sub
		if paidBack != nil {
			if err := s.endPaidBack(ctx, paidBack); err != nil {
				return err
			}
		}
		if input.CardChanged && sub.ExternalSubscriptionID != "" {
			if err := s.gateway.UseCustomerCard(ctx, input.ExternalCustomerID, sub.ExternalSubscriptionID); err != nil {
				return err
			}
		}
		current, err := s.currentSubscription(ctx, sub, input.ExternalSubscriptionID)
		if err != nil {
			return err
		}
		if err := s.subs.CreateWebhookEvent(ctx, s.webhookEvent(input)); err != nil {
			return err
		}
		if sub.ExternalCheckoutID == "" {
			sub.ExternalCheckoutID = input.ExternalCheckoutID
		}
		if current != nil {
			s.apply(sub, current)
		}
		if input.OccurredAt.After(sub.LastEventAt) {
			sub.LastEventAt = input.OccurredAt
		}
		sub.UpdatedAt = s.now()
		after = *sub
		return s.subs.Update(ctx, sub)
	})
	if errors.Is(err, domain.ErrAlreadyExists) {
		return &SubscriptionWebhookOutput{Processed: false, UserID: found.UserID}, nil
	}
	if err != nil {
		return nil, err
	}
	s.notifyChange(ctx, &before, &after, input)
	return &SubscriptionWebhookOutput{Processed: true, UserID: found.UserID}, nil
}

func (s *Service) webhookEvent(input SubscriptionWebhookInput) *domain.SubscriptionWebhookEvent {
	now := s.now()
	return &domain.SubscriptionWebhookEvent{ID: input.EventID, EventType: input.Event, ProcessedAt: now, CreatedAt: now}
}

func (s *Service) recordEvent(ctx context.Context, input SubscriptionWebhookInput) error {
	err := s.subs.CreateWebhookEvent(ctx, s.webhookEvent(input))
	if errors.Is(err, domain.ErrAlreadyExists) {
		return nil
	}
	return err
}

func (s *Service) currentSubscription(ctx context.Context, sub *domain.Subscription, externalID string) (*StripeSubscription, error) {
	if externalID == "" {
		return nil, nil
	}
	reported, err := s.gateway.GetSubscription(ctx, externalID)
	if err != nil {
		return nil, err
	}
	if sub.ExternalSubscriptionID == "" || sub.ExternalSubscriptionID == externalID {
		return reported, nil
	}
	if !reported.GrantsAccess() {
		return nil, nil
	}
	known, err := s.gateway.GetSubscription(ctx, sub.ExternalSubscriptionID)
	if errors.Is(err, domain.ErrNotFound) {
		return reported, nil
	}
	if err != nil {
		return nil, err
	}
	if known.GrantsAccess() {
		return known, nil
	}
	return reported, nil
}

func (s *Service) apply(sub *domain.Subscription, current *StripeSubscription) {
	sub.ExternalSubscriptionID = current.ID
	if current.CustomerID != "" {
		sub.ExternalCustomerID = current.CustomerID
	}
	if current.PriceID != "" {
		sub.PlanProductID = current.PriceID
	}
	if current.Frequency != "" {
		sub.BillingCycle = current.Frequency
	}
	switch {
	case current.GrantsAccess():
		sub.Status = domain.SubscriptionStatusActive
		sub.CurrentPeriodStart = current.PeriodStart
		sub.CurrentPeriodEnd = current.PeriodEnd
		sub.EntitlementExpiresAt = current.PeriodEnd.Add(s.renewalGrace)
	case current.Ended() || current.Status == stripeStatusUnpaid:
		endedAt := current.EndedAt
		if endedAt.IsZero() {
			endedAt = s.now()
		}
		sub.Status = domain.SubscriptionStatusCancelled
		sub.CurrentPeriodEnd = endedAt
		sub.EntitlementExpiresAt = endedAt
	default:
		sub.Status = domain.SubscriptionStatusPending
	}
}

func (s *Service) notifyChange(ctx context.Context, before, after *domain.Subscription, input SubscriptionWebhookInput) {
	change := subscriptionChange(before, after)
	if change == "" {
		return
	}
	user, err := s.users.GetByID(ctx, after.UserID)
	if err != nil {
		user = &domain.User{ID: after.UserID}
	}
	occurredAt := input.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = s.now()
	}
	fields := map[string]string{
		"billing_cycle":            after.BillingCycle,
		"checkout_id":              after.ExternalCheckoutID,
		"customer_id":              after.ExternalCustomerID,
		"external_subscription_id": after.ExternalSubscriptionID,
		"plan_product_id":          after.PlanProductID,
		"status":                   string(after.Status),
		"webhook_event_id":         input.EventID,
	}
	setDevOpsField(fields, "current_period_end", formatDevOpsTime(after.CurrentPeriodEnd))
	setDevOpsField(fields, "entitlement_expires_at", formatDevOpsTime(after.EntitlementExpiresAt))
	setDevOpsField(fields, "occurred_at", formatDevOpsTime(occurredAt))
	s.notifyDevOps(ctx, devops.Event{
		Type:        change,
		UserID:      after.UserID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		OccurredAt:  occurredAt,
		Fields:      fields,
	})
}

func subscriptionChange(before, after *domain.Subscription) string {
	wasActive := before.Status == domain.SubscriptionStatusActive
	switch {
	case after.Status == domain.SubscriptionStatusActive && !wasActive:
		return "subscription.completed"
	case after.Status == domain.SubscriptionStatusActive && after.CurrentPeriodEnd.After(before.CurrentPeriodEnd):
		return "subscription.renewed"
	case after.Status == domain.SubscriptionStatusCancelled && before.Status != domain.SubscriptionStatusCancelled:
		return "subscription.cancelled"
	default:
		return ""
	}
}
