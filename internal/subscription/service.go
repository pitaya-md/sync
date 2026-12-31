package subscription

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/devops"
	"github.com/pitaya-md/sync/internal/domain"
)

const defaultSubscriptionRenewalGrace = 48 * time.Hour

type Service struct {
	tx            Transactor
	subs          SubscriptionRepository
	gateway       Gateway
	users         UserRepository
	devops        devops.Notifier
	planProduct   string
	renewalGrace  time.Duration
	checkoutLocks sync.Map
	now           func() time.Time
}

type Deps struct {
	Subscriptions SubscriptionRepository
	Gateway       Gateway
	Users         UserRepository
	PlanProduct   string
	RenewalGrace  time.Duration
	DevOps        devops.Notifier
	Tx            Transactor
}

type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

func NewService(d Deps) *Service {
	renewalGrace := d.RenewalGrace
	if renewalGrace <= 0 {
		renewalGrace = defaultSubscriptionRenewalGrace
	}
	return &Service{
		tx:           d.Tx,
		subs:         d.Subscriptions,
		gateway:      d.Gateway,
		users:        d.Users,
		devops:       d.DevOps,
		planProduct:  d.PlanProduct,
		renewalGrace: renewalGrace,
		now:          time.Now,
	}
}

type CreateCheckoutInput struct {
	UserID        uuid.UUID
	ReturnURL     string
	CompletionURL string
}

type CreateCheckoutOutput struct {
	CheckoutURL string
}

type SubscriptionWebhookInput struct {
	EventID                string
	Event                  string
	ExternalSubscriptionID string
	ExternalCheckoutID     string
	ExternalID             string
	ExternalCustomerID     string
	Status                 string
	Frequency              string
	TrialEndsAt            time.Time
	CurrentPeriodStart     time.Time
	CurrentPeriodEnd       time.Time
	PlanPriceID            string
	OccurredAt             time.Time
}

type SubscriptionWebhookOutput struct {
	Processed bool
	UserID    uuid.UUID
}

func (s *Service) CheckActive(ctx context.Context, userID uuid.UUID) error {
	sub, err := s.subs.GetByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrSubscriptionRequired
		}
		return err
	}
	if !sub.IsActiveAt(s.now()) {
		return sub.AccessError()
	}
	return nil
}

func (s *Service) CreateCheckout(ctx context.Context, input CreateCheckoutInput) (*CreateCheckoutOutput, error) {
	if strings.TrimSpace(input.ReturnURL) == "" {
		return nil, domain.ErrInvalidInput
	}

	unlock := s.lockCheckout(input.UserID)
	defer unlock()

	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return nil, err
	}

	now := s.now()
	sub, created, err := s.prepareCheckoutSubscription(ctx, input.UserID, now)
	if err != nil {
		return nil, err
	}

	if sub.ExternalCustomerID == "" {
		customerID, err := s.gateway.CreateCustomer(ctx, CustomerInput{
			UserID: user.ID,
			Email:  user.Email,
		})
		if err != nil {
			return nil, err
		}
		sub.ExternalCustomerID = customerID
		sub.UpdatedAt = s.now()
		if err := s.subs.Update(ctx, sub); err != nil {
			return nil, err
		}
	}

	checkout, err := s.gateway.CreateSubscriptionCheckout(ctx, CheckoutInput{
		CustomerID:    sub.ExternalCustomerID,
		ExternalID:    sub.ID.String(),
		ReturnURL:     strings.TrimSpace(input.ReturnURL),
		CompletionURL: strings.TrimSpace(input.CompletionURL),
		Metadata: map[string]string{
			"subscription_id": sub.ID.String(),
			"user_id":         input.UserID.String(),
		},
	})
	if err != nil {
		return nil, err
	}

	sub.ExternalCheckoutID = checkout.ID
	sub.UpdatedAt = s.now()
	if err := s.subs.Update(ctx, sub); err != nil {
		return nil, err
	}

	s.notifyDevOps(ctx, devops.Event{
		Type:        "subscription.checkout_created",
		UserID:      user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		OccurredAt:  now,
		Fields: map[string]string{
			"checkout_id":      checkout.ID,
			"customer_id":      sub.ExternalCustomerID,
			"plan_product_id":  sub.PlanProductID,
			"status":           string(sub.Status),
			"subscription_id":  sub.ID.String(),
			"used_existing_id": boolDevOpsField(!created),
		},
	})

	return &CreateCheckoutOutput{CheckoutURL: checkout.URL}, nil
}

func (s *Service) prepareCheckoutSubscription(ctx context.Context, userID uuid.UUID, now time.Time) (*domain.Subscription, bool, error) {
	existing, err := s.subs.GetByUserID(ctx, userID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, false, err
	}
	if existing == nil {
		sub := &domain.Subscription{
			ID:            uuid.New(),
			UserID:        userID,
			Status:        domain.SubscriptionStatusPending,
			PlanProductID: s.planProduct,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		if err := s.subs.Create(ctx, sub); err != nil {
			if !errors.Is(err, domain.ErrAlreadyExists) {
				return nil, false, err
			}
			existing, err = s.subs.GetByUserID(ctx, userID)
			if err != nil {
				return nil, false, err
			}
			return s.checkoutSubscriptionFromExisting(existing, now), false, nil
		}
		return sub, true, nil
	}
	return s.checkoutSubscriptionFromExisting(existing, now), false, nil
}

func (s *Service) checkoutSubscriptionFromExisting(existing *domain.Subscription, now time.Time) *domain.Subscription {
	sub := *existing
	sub.UpdatedAt = now
	if s.planProduct != "" {
		sub.PlanProductID = s.planProduct
	}
	if existing.Status != domain.SubscriptionStatusActive || !existing.IsActiveAt(now) {
		sub.Status = domain.SubscriptionStatusPending
	}
	return &sub
}

func (s *Service) lockCheckout(userID uuid.UUID) func() {
	value, _ := s.checkoutLocks.LoadOrStore(userID, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	lock.Lock()
	return lock.Unlock
}

func (s *Service) HandleWebhook(ctx context.Context, input SubscriptionWebhookInput) (*SubscriptionWebhookOutput, error) {
	if strings.TrimSpace(input.EventID) == "" || strings.TrimSpace(input.Event) == "" {
		return nil, domain.ErrInvalidInput
	}

	now := s.now()
	var (
		output  *SubscriptionWebhookOutput
		applied *domain.Subscription
	)
	err := s.runInTx(ctx, func(ctx context.Context) error {
		event := &domain.SubscriptionWebhookEvent{ID: input.EventID, EventType: input.Event, CreatedAt: now}
		if err := s.subs.CreateWebhookEvent(ctx, event); err != nil {
			if errors.Is(err, domain.ErrAlreadyExists) {
				output = &SubscriptionWebhookOutput{Processed: false}
				return nil
			}
			return err
		}

		sub, err := s.findSubscriptionForWebhook(ctx, input)
		if errors.Is(err, domain.ErrNotFound) {
			output = &SubscriptionWebhookOutput{Processed: true}
			return s.subs.MarkWebhookEventProcessed(ctx, input.EventID, now)
		}
		if err != nil {
			return err
		}

		if stale := !input.OccurredAt.IsZero() && input.OccurredAt.Before(sub.LastEventAt); stale {
			output = &SubscriptionWebhookOutput{Processed: false, UserID: sub.UserID}
			return s.subs.MarkWebhookEventProcessed(ctx, input.EventID, now)
		}
		if err := s.applyWebhook(sub, input); err != nil {
			return err
		}
		if !input.OccurredAt.IsZero() {
			sub.LastEventAt = input.OccurredAt
		}
		sub.UpdatedAt = now
		if err := s.subs.Update(ctx, sub); err != nil {
			return err
		}
		if err := s.subs.MarkWebhookEventProcessed(ctx, input.EventID, now); err != nil {
			return err
		}
		applied = sub
		output = &SubscriptionWebhookOutput{Processed: true, UserID: sub.UserID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if applied != nil {
		s.notifySubscriptionWebhook(ctx, applied, input, now)
	}
	return output, nil
}

func (s *Service) runInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if s.tx == nil {
		return fn(ctx)
	}
	return s.tx.RunInTx(ctx, fn)
}

func (s *Service) GetStatus(ctx context.Context, userID uuid.UUID) (*domain.Subscription, error) {
	sub, err := s.subs.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return sub, nil
}

func (s *Service) findSubscriptionForWebhook(ctx context.Context, input SubscriptionWebhookInput) (*domain.Subscription, error) {
	if id, err := uuid.Parse(input.ExternalID); err == nil {
		if sub, err := s.subs.GetByID(ctx, id); err == nil {
			return sub, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	if input.ExternalSubscriptionID != "" {
		if sub, err := s.subs.GetByExternalSubscriptionID(ctx, input.ExternalSubscriptionID); err == nil {
			return sub, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	if input.ExternalCheckoutID != "" {
		if sub, err := s.subs.GetByExternalCheckoutID(ctx, input.ExternalCheckoutID); err == nil {
			return sub, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	if input.ExternalCustomerID != "" {
		return s.subs.GetByExternalCustomerID(ctx, input.ExternalCustomerID)
	}
	return nil, domain.ErrNotFound
}

func (s *Service) applyWebhook(sub *domain.Subscription, input SubscriptionWebhookInput) error {
	if input.ExternalSubscriptionID != "" {
		sub.ExternalSubscriptionID = input.ExternalSubscriptionID
	}
	if input.ExternalCheckoutID != "" {
		sub.ExternalCheckoutID = input.ExternalCheckoutID
	}
	if input.ExternalCustomerID != "" {
		sub.ExternalCustomerID = input.ExternalCustomerID
	}
	if strings.TrimSpace(input.PlanPriceID) != "" {
		sub.PlanProductID = strings.TrimSpace(input.PlanPriceID)
	} else if s.planProduct != "" {
		sub.PlanProductID = s.planProduct
	}

	switch input.Event {
	case "subscription.completed", "subscription.renewed":
		return s.activateSubscription(sub, input)
	case "subscription.trial_started":
		return s.activateTrial(sub, input)
	case "subscription.pending":
		sub.Status = domain.SubscriptionStatusPending
		return nil
	case "subscription.cancelled":
		effectiveAt := webhookEffectiveTime(input, s.now())
		if !input.CurrentPeriodEnd.IsZero() {
			effectiveAt = input.CurrentPeriodEnd
		}
		sub.Status = domain.SubscriptionStatusCancelled
		sub.CurrentPeriodEnd = effectiveAt
		sub.EntitlementExpiresAt = effectiveAt
		return nil
	default:
		return nil
	}
}

func (s *Service) activateSubscription(sub *domain.Subscription, input SubscriptionWebhookInput) error {
	effectiveAt := webhookEffectiveTime(input, s.now())
	periodStart := effectiveAt
	if !input.CurrentPeriodStart.IsZero() {
		periodStart = input.CurrentPeriodStart
	}
	periodEnd := input.CurrentPeriodEnd
	if periodEnd.IsZero() {
		var err error
		periodEnd, err = periodEndForFrequency(periodStart, input.Frequency)
		if err != nil {
			return err
		}
	}
	sub.Status = domain.SubscriptionStatusActive
	sub.CurrentPeriodStart = periodStart
	sub.CurrentPeriodEnd = periodEnd
	sub.EntitlementExpiresAt = periodEnd.Add(s.renewalGrace)
	if frequency := strings.ToUpper(strings.TrimSpace(input.Frequency)); frequency != "" {
		sub.BillingCycle = frequency
	}
	return nil
}

func (s *Service) activateTrial(sub *domain.Subscription, input SubscriptionWebhookInput) error {
	effectiveAt := webhookEffectiveTime(input, s.now())
	periodStart := effectiveAt
	if !input.CurrentPeriodStart.IsZero() {
		periodStart = input.CurrentPeriodStart
	}
	expiresAt := input.TrialEndsAt
	if expiresAt.IsZero() {
		expiresAt = input.CurrentPeriodEnd
	}
	if expiresAt.IsZero() {
		var err error
		expiresAt, err = periodEndForFrequency(periodStart, input.Frequency)
		if err != nil {
			return err
		}
	}
	sub.Status = domain.SubscriptionStatusActive
	sub.CurrentPeriodStart = periodStart
	sub.CurrentPeriodEnd = expiresAt
	sub.EntitlementExpiresAt = expiresAt.Add(s.renewalGrace)
	if frequency := strings.ToUpper(strings.TrimSpace(input.Frequency)); frequency != "" {
		sub.BillingCycle = frequency
	}
	return nil
}

func webhookEffectiveTime(input SubscriptionWebhookInput, fallback time.Time) time.Time {
	if !input.OccurredAt.IsZero() {
		return input.OccurredAt
	}
	return fallback
}

func periodEndForFrequency(start time.Time, frequency string) (time.Time, error) {
	switch strings.ToUpper(strings.TrimSpace(frequency)) {
	case "WEEKLY":
		return start.AddDate(0, 0, 7), nil
	case "MONTHLY":
		return start.AddDate(0, 1, 0), nil
	case "QUARTERLY":
		return start.AddDate(0, 3, 0), nil
	case "SEMIANNUALLY":
		return start.AddDate(0, 6, 0), nil
	case "ANNUALLY":
		return start.AddDate(1, 0, 0), nil
	default:
		return time.Time{}, domain.ErrInvalidInput
	}
}

func (s *Service) notifySubscriptionWebhook(ctx context.Context, sub *domain.Subscription, input SubscriptionWebhookInput, fallback time.Time) {
	if !shouldNotifySubscriptionWebhook(input.Event) {
		return
	}

	user, err := s.users.GetByID(ctx, sub.UserID)
	if err != nil {
		user = &domain.User{ID: sub.UserID}
	}

	fields := map[string]string{
		"billing_cycle":            sub.BillingCycle,
		"checkout_id":              sub.ExternalCheckoutID,
		"customer_id":              sub.ExternalCustomerID,
		"external_subscription_id": sub.ExternalSubscriptionID,
		"frequency":                input.Frequency,
		"plan_product_id":          sub.PlanProductID,
		"status":                   string(sub.Status),
		"webhook_event_id":         input.EventID,
	}
	setDevOpsField(fields, "current_period_end", formatDevOpsTime(sub.CurrentPeriodEnd))
	setDevOpsField(fields, "entitlement_expires_at", formatDevOpsTime(sub.EntitlementExpiresAt))
	setDevOpsField(fields, "occurred_at", formatDevOpsTime(webhookEffectiveTime(input, fallback)))

	s.notifyDevOps(ctx, devops.Event{
		Type:        input.Event,
		UserID:      sub.UserID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		OccurredAt:  webhookEffectiveTime(input, fallback),
		Fields:      fields,
	})
}

func shouldNotifySubscriptionWebhook(event string) bool {
	switch event {
	case "subscription.completed", "subscription.renewed", "subscription.cancelled", "subscription.trial_started":
		return true
	default:
		return false
	}
}

func (s *Service) notifyDevOps(ctx context.Context, event devops.Event) {
	if s.devops == nil {
		return
	}
	_ = s.devops.Notify(ctx, event)
}

func setDevOpsField(fields map[string]string, key string, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	fields[key] = value
}

func formatDevOpsTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func boolDevOpsField(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
