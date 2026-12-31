package subscription

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

func (s *Service) HasPlan(ctx context.Context, userID uuid.UUID) (bool, error) {
	sub, err := s.subs.GetByUserID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return sub.IsActiveAt(s.now()), nil
}

func (s *Service) CloseAccount(ctx context.Context, userID uuid.UUID, erase func(ctx context.Context) error) error {
	unlock := s.lockUser(userID)
	defer unlock()

	return s.runInTx(ctx, func(ctx context.Context) error {
		sub, err := s.lockedSubscription(ctx, userID)
		if err != nil {
			return err
		}
		if err := erase(ctx); err != nil {
			return err
		}
		if sub == nil {
			return nil
		}
		if err := s.endPayments(ctx, sub); err != nil {
			return errors.Join(domain.ErrBillingUnavailable, err)
		}
		return nil
	})
}

func (s *Service) lockedSubscription(ctx context.Context, userID uuid.UUID) (*domain.Subscription, error) {
	found, err := s.subs.GetByUserID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sub, err := s.subs.GetForUpdate(ctx, found.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	return sub, err
}

func (s *Service) endPayments(ctx context.Context, sub *domain.Subscription) error {
	checkout, err := s.previousCheckout(ctx, sub)
	if err != nil {
		return err
	}
	if checkout.Open {
		if err := s.gateway.ExpireCheckout(ctx, checkout.ID); err != nil {
			return err
		}
	}
	for _, id := range []string{checkout.SubscriptionID, sub.ExternalSubscriptionID} {
		live, err := s.liveSubscription(ctx, id)
		if err != nil {
			return err
		}
		if live == nil {
			continue
		}
		if err := s.gateway.CancelSubscription(ctx, live.ID); err != nil {
			return err
		}
	}
	return nil
}
