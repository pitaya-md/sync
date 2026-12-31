package subscription

import (
	"context"
	"errors"
	"strings"

	"github.com/pitaya-md/sync/internal/devops"
	"github.com/pitaya-md/sync/internal/domain"
)

func (s *Service) CreateCheckout(ctx context.Context, input CreateCheckoutInput) (*CreateCheckoutOutput, error) {
	returnURL := strings.TrimSpace(input.ReturnURL)
	completionURL := strings.TrimSpace(input.CompletionURL)
	if !s.site.Owns(returnURL) || (completionURL != "" && !s.site.Owns(completionURL)) {
		return nil, domain.ErrInvalidInput
	}

	unlock := s.lockUser(input.UserID)
	defer unlock()

	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return nil, err
	}
	sub, err := s.customerOf(ctx, user)
	if err != nil {
		return nil, err
	}

	var (
		checkout   *Checkout
		subscribed bool
		created    bool
	)
	err = s.runInTx(ctx, func(ctx context.Context) error {
		checkout, subscribed, created = nil, false, false
		locked, err := s.subs.GetForUpdate(ctx, sub.ID)
		if err != nil {
			return err
		}
		sub = locked

		previous, err := s.previousCheckout(ctx, sub)
		if err != nil {
			return err
		}
		live, err := s.liveSubscription(ctx, previous.SubscriptionID, sub.ExternalSubscriptionID)
		if err != nil {
			return err
		}
		if live != nil {
			subscribed = true
			s.apply(sub, live)
			sub.UpdatedAt = s.now()
			return s.subs.Update(ctx, sub)
		}
		if previous.Open {
			checkout = previous
			return nil
		}

		checkout, err = s.gateway.CreateSubscriptionCheckout(ctx, CheckoutInput{
			CustomerID:    sub.ExternalCustomerID,
			ExternalID:    sub.ID.String(),
			ReturnURL:     returnURL,
			CompletionURL: completionURL,
			Metadata: map[string]string{
				"subscription_id": sub.ID.String(),
				"user_id":         user.ID.String(),
			},
		})
		if err != nil {
			return err
		}
		created = true
		sub.ExternalCheckoutID = checkout.ID
		sub.UpdatedAt = s.now()
		return s.subs.Update(ctx, sub)
	})
	if err != nil {
		return nil, err
	}
	if subscribed {
		return nil, domain.ErrAlreadySubscribed
	}
	if created {
		s.notifyDevOps(ctx, devops.Event{
			Type:        "subscription.checkout_created",
			UserID:      user.ID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			OccurredAt:  s.now(),
			Fields: map[string]string{
				"checkout_id":     checkout.ID,
				"customer_id":     sub.ExternalCustomerID,
				"plan_product_id": s.planProduct,
				"status":          string(sub.Status),
				"subscription_id": sub.ID.String(),
			},
		})
	}
	return &CreateCheckoutOutput{CheckoutURL: checkout.URL}, nil
}

func (s *Service) customerOf(ctx context.Context, user *domain.User) (*domain.Subscription, error) {
	sub, err := s.subs.GetByUserID(ctx, user.ID)
	if errors.Is(err, domain.ErrNotFound) {
		sub, err = s.createPending(ctx, user)
	}
	if err != nil || sub.ExternalCustomerID != "" {
		return sub, err
	}
	err = s.runInTx(ctx, func(ctx context.Context) error {
		locked, err := s.subs.GetForUpdate(ctx, sub.ID)
		if err != nil {
			return err
		}
		sub = locked
		if sub.ExternalCustomerID != "" {
			return nil
		}
		customerID, err := s.gateway.CreateCustomer(ctx, CustomerInput{UserID: user.ID, Email: user.Email})
		if err != nil {
			return err
		}
		sub.ExternalCustomerID = customerID
		sub.UpdatedAt = s.now()
		return s.subs.Update(ctx, sub)
	})
	return sub, err
}

func (s *Service) createPending(ctx context.Context, user *domain.User) (*domain.Subscription, error) {
	now := s.now()
	sub := newPendingSubscription(user.ID, s.planProduct, now)
	err := s.subs.Create(ctx, sub)
	if errors.Is(err, domain.ErrAlreadyExists) {
		return s.subs.GetByUserID(ctx, user.ID)
	}
	return sub, err
}

func (s *Service) previousCheckout(ctx context.Context, sub *domain.Subscription) (*Checkout, error) {
	if sub.ExternalCheckoutID == "" {
		return &Checkout{}, nil
	}
	checkout, err := s.gateway.GetCheckout(ctx, sub.ExternalCheckoutID)
	if errors.Is(err, domain.ErrNotFound) {
		return &Checkout{}, nil
	}
	return checkout, err
}

func (s *Service) liveSubscription(ctx context.Context, externalIDs ...string) (*StripeSubscription, error) {
	for _, id := range externalIDs {
		if id == "" {
			continue
		}
		found, err := s.gateway.GetSubscription(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !found.Ended() {
			return found, nil
		}
	}
	return nil, nil
}
