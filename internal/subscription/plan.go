package subscription

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const (
	PlanFree   = "free"
	PlanDragon = "dragon"
)

type PlanLimits struct {
	StorageBytes int64
	Vaults       int
	Devices      int
}

type PlanBook struct {
	checker *EntitlementChecker
	free    PlanLimits
	dragon  PlanLimits
}

func NewPlanBook(checker *EntitlementChecker, free, dragon PlanLimits) *PlanBook {
	return &PlanBook{checker: checker, free: free, dragon: dragon}
}

func (p *PlanBook) Resolve(ctx context.Context, userID uuid.UUID) (string, PlanLimits, error) {
	if p == nil || p.checker == nil {
		return PlanFree, PlanLimits{}, nil
	}
	err := p.checker.Check(ctx, userID)
	if err == nil {
		return PlanDragon, p.dragon, nil
	}
	if errors.Is(err, domain.ErrSubscriptionRequired) || errors.Is(err, domain.ErrSubscriptionExpired) {
		return PlanFree, p.free, nil
	}
	return "", PlanLimits{}, err
}

func CapLimit(plan, tenancy int) int {
	if plan <= 0 {
		return tenancy
	}
	if tenancy <= 0 || plan < tenancy {
		return plan
	}
	return tenancy
}
