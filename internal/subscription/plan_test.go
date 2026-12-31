package subscription

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/stretchr/testify/require"
)

func TestPlanBookResolve(t *testing.T) {
	repo := fake.NewSubscriptionRepository()
	book := NewPlanBook(NewEntitlementChecker(repo, time.Minute), PlanLimits{StorageBytes: 100, Vaults: 3, Devices: 5}, PlanLimits{StorageBytes: 500, Vaults: 20, Devices: 10})
	userID := uuid.New()

	plan, limits, err := book.Resolve(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, PlanFree, plan)
	require.Equal(t, int64(100), limits.StorageBytes)

	now := time.Now()
	require.NoError(t, repo.Create(context.Background(), &domain.Subscription{
		ID:                 uuid.New(),
		UserID:             userID,
		Status:             domain.SubscriptionStatusActive,
		CurrentPeriodStart: now.Add(-time.Hour),
		CurrentPeriodEnd:   now.Add(time.Hour),
		CreatedAt:          now,
		UpdatedAt:          now,
	}))

	plan, limits, err = book.Resolve(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, PlanDragon, plan)
	require.Equal(t, int64(500), limits.StorageBytes)
}

func TestCapLimit(t *testing.T) {
	require.Equal(t, 3, CapLimit(3, 0))
	require.Equal(t, 3, CapLimit(3, 10))
	require.Equal(t, 10, CapLimit(20, 10))
	require.Equal(t, 10, CapLimit(0, 10))
}
