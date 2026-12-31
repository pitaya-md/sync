package subscription

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/rs/zerolog"
)

type Billing struct {
	Stored *domain.Subscription
	Stripe *StripeSubscription
}

func (s *Service) Billing(ctx context.Context, userID uuid.UUID) (*Billing, error) {
	sub, err := s.subs.GetByUserID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return &Billing{}, nil
	}
	if err != nil {
		return nil, err
	}
	billing := &Billing{Stored: sub}
	if sub.ExternalSubscriptionID == "" {
		return billing, nil
	}
	billing.Stripe, err = s.gateway.GetSubscription(ctx, sub.ExternalSubscriptionID)
	if err != nil {
		zerolog.Ctx(ctx).Warn().Err(err).Msg("billing details unavailable")
	}
	return billing, nil
}

func (s *Service) RefreshBilling(ctx context.Context, userID uuid.UUID) (*Billing, error) {
	unlock := s.lockUser(userID)
	defer unlock()

	found, err := s.subs.GetByUserID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return &Billing{}, nil
	}
	if err != nil {
		return nil, err
	}
	billing := &Billing{}
	err = s.runInTx(ctx, func(ctx context.Context) error {
		sub, err := s.subs.GetForUpdate(ctx, found.ID)
		if err != nil {
			return err
		}
		checkout, err := s.previousCheckout(ctx, sub)
		if err != nil {
			return err
		}
		billing.Stored = sub
		reported := checkout.SubscriptionID
		if reported == "" {
			reported = sub.ExternalSubscriptionID
		}
		current, err := s.currentSubscription(ctx, sub, reported)
		if err != nil {
			return err
		}
		if current == nil && sub.ExternalSubscriptionID != "" {
			current, err = s.gateway.GetSubscription(ctx, sub.ExternalSubscriptionID)
			if err != nil {
				return err
			}
		}
		billing.Stripe = current
		if current == nil {
			return nil
		}
		s.apply(sub, current)
		sub.UpdatedAt = s.now()
		return s.subs.Update(ctx, sub)
	})
	if err != nil {
		return nil, err
	}
	return billing, nil
}

func (s *Service) OpenPortal(ctx context.Context, userID uuid.UUID, action PortalAction, returnURL string) (string, error) {
	if !s.site.Owns(returnURL) {
		return "", domain.ErrInvalidInput
	}
	sub, err := s.subs.GetByUserID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", domain.ErrSubscriptionRequired
	}
	if err != nil {
		return "", err
	}
	switch action {
	case PortalCard, PortalInvoices:
	case PortalCancel:
		if sub.ExternalSubscriptionID == "" {
			return "", domain.ErrSubscriptionRequired
		}
	default:
		return "", domain.ErrInvalidInput
	}
	if sub.ExternalCustomerID == "" {
		return "", domain.ErrSubscriptionRequired
	}
	return s.gateway.CreatePortal(ctx, PortalInput{
		CustomerID: sub.ExternalCustomerID, SubscriptionID: sub.ExternalSubscriptionID, Action: action, ReturnURL: returnURL,
	})
}

func (s *Service) endPaidBack(ctx context.Context, invoice *PaidInvoice) error {
	paid, err := s.gateway.GetSubscription(ctx, invoice.SubscriptionID)
	if err != nil {
		return err
	}
	if paid.Ended() || paid.LatestInvoiceID != invoice.ID {
		return nil
	}
	return s.gateway.CancelSubscription(ctx, invoice.SubscriptionID)
}
