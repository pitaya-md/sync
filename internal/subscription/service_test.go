package subscription_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/pitaya-md/sync/internal/subscription"
	"github.com/pitaya-md/sync/internal/subscription/stripetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pricingPage = "https://site.pitaya.local/pricing"

var (
	periodStart = time.Now().UTC().Truncate(time.Second)
	periodEnd   = periodStart.AddDate(0, 1, 0)
)

type subscriptionTestSetup struct {
	uc       *subscription.Service
	subRepo  *fake.SubscriptionRepository
	users    *fake.UserRepository
	stripe   *stripetest.Gateway
	notifier *recordingDevOpsNotifier
}

func newSubscriptionTestSetup() *subscriptionTestSetup {
	s := &subscriptionTestSetup{
		subRepo:  fake.NewSubscriptionRepository(),
		users:    fake.NewUserRepository(),
		stripe:   stripetest.NewGateway(),
		notifier: &recordingDevOpsNotifier{},
	}
	s.uc = subscription.NewService(subscription.Deps{
		Subscriptions: s.subRepo, Gateway: s.stripe, Users: s.users, DevOps: s.notifier,
		PlanProduct: "price_123", SiteURL: "https://site.pitaya.local", RenewalGrace: 48 * time.Hour,
	})
	return s
}

func (s *subscriptionTestSetup) checkout(user *domain.User) (string, error) {
	output, err := s.uc.CreateCheckout(context.Background(), subscription.CreateCheckoutInput{UserID: user.ID, ReturnURL: pricingPage})
	if err != nil {
		return "", err
	}
	return output.CheckoutURL, nil
}

func (s *subscriptionTestSetup) startCheckout(t *testing.T) (*domain.User, *domain.Subscription) {
	t.Helper()
	user := createTestUser(t, s.users)
	_, err := s.checkout(user)
	require.NoError(t, err)
	return user, s.stored(t, user.ID)
}

func (s *subscriptionTestSetup) stored(t *testing.T, userID uuid.UUID) *domain.Subscription {
	t.Helper()
	sub, err := s.subRepo.GetByUserID(context.Background(), userID)
	require.NoError(t, err)
	return sub
}

func (s *subscriptionTestSetup) event(sub *domain.Subscription, id, externalID string, at time.Time) (*subscription.SubscriptionWebhookOutput, error) {
	return s.uc.HandleWebhook(context.Background(), subscription.SubscriptionWebhookInput{
		EventID: id, Event: "customer.subscription.updated", ExternalSubscriptionID: externalID, ExternalID: sub.ID.String(), OccurredAt: at,
	})
}

func inStripe(id, status string) subscription.StripeSubscription {
	return subscription.StripeSubscription{ID: id, Status: status, PriceID: "price_123", Frequency: "MONTHLY", PeriodStart: periodStart, PeriodEnd: periodEnd}
}

func createTestUser(t *testing.T, users *fake.UserRepository) *domain.User {
	t.Helper()
	user := &domain.User{
		ID:           uuid.New(),
		Email:        fmt.Sprintf("test-%s@example.com", uuid.New().String()[:8]),
		PasswordHash: "hash",
		DisplayName:  "Test User",
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	require.NoError(t, users.Create(context.Background(), user))
	return user
}

func TestCheckActive_NoSubscription(t *testing.T) {
	s := newSubscriptionTestSetup()
	err := s.uc.CheckActive(context.Background(), uuid.New())
	assert.ErrorIs(t, err, domain.ErrSubscriptionRequired)
}

func TestCheckActive_ActiveSubscription(t *testing.T) {
	s := newSubscriptionTestSetup()
	userID := uuid.New()
	now := time.Now()
	sub := &domain.Subscription{
		ID:                 uuid.New(),
		UserID:             userID,
		ExternalCustomerID: "cust_123",
		Status:             domain.SubscriptionStatusActive,
		CurrentPeriodStart: now.AddDate(0, 0, -15),
		CurrentPeriodEnd:   now.AddDate(0, 0, 15),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, s.subRepo.Create(context.Background(), sub))

	err := s.uc.CheckActive(context.Background(), userID)
	assert.NoError(t, err)
}

func TestCheckActive_ExpiredSubscription(t *testing.T) {
	s := newSubscriptionTestSetup()
	userID := uuid.New()
	now := time.Now()
	sub := &domain.Subscription{
		ID:                 uuid.New(),
		UserID:             userID,
		ExternalCustomerID: "cust_123",
		Status:             domain.SubscriptionStatusActive,
		CurrentPeriodStart: now.AddDate(0, -2, 0),
		CurrentPeriodEnd:   now.AddDate(0, -1, 0),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, s.subRepo.Create(context.Background(), sub))

	err := s.uc.CheckActive(context.Background(), userID)
	assert.ErrorIs(t, err, domain.ErrSubscriptionExpired)
}

func TestCheckActive_CancelledSubscription(t *testing.T) {
	s := newSubscriptionTestSetup()
	userID := uuid.New()
	now := time.Now()
	sub := &domain.Subscription{
		ID:                 uuid.New(),
		UserID:             userID,
		ExternalCustomerID: "cust_123",
		Status:             domain.SubscriptionStatusCancelled,
		CurrentPeriodStart: now.AddDate(0, 0, -15),
		CurrentPeriodEnd:   now.AddDate(0, 0, 15),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, s.subRepo.Create(context.Background(), sub))

	err := s.uc.CheckActive(context.Background(), userID)
	assert.ErrorIs(t, err, domain.ErrSubscriptionExpired)
}

func TestCheckoutOpensAStripePage(t *testing.T) {
	s := newSubscriptionTestSetup()
	user := createTestUser(t, s.users)

	address, err := s.checkout(user)
	require.NoError(t, err)

	sub := s.stored(t, user.ID)
	assert.Equal(t, "https://checkout.stripe.test/cs_1", address)
	assert.Equal(t, domain.SubscriptionStatusPending, sub.Status)
	assert.Equal(t, "cs_1", sub.ExternalCheckoutID)
	assert.Equal(t, sub.ID.String(), s.stripe.LastCheckout.ExternalID)
	assert.Equal(t, sub.ExternalCustomerID, s.stripe.LastCheckout.CustomerID)
	assert.Equal(t, user.ID.String(), s.stripe.LastCheckout.Metadata["user_id"])
	require.Len(t, s.notifier.events, 1)
	assert.Equal(t, "subscription.checkout_created", s.notifier.events[0].Type)
}

func TestCheckoutReturnsOnlyToTheSite(t *testing.T) {
	s := newSubscriptionTestSetup()
	user := createTestUser(t, s.users)
	for _, address := range []string{"", "https://evil.example/pricing", "https://site.pitaya.local.evil.example/", "https://site.pitaya.local@evil.example/", "pitaya://billing"} {
		_, err := s.uc.CreateCheckout(context.Background(), subscription.CreateCheckoutInput{UserID: user.ID, ReturnURL: address})
		assert.ErrorIs(t, err, domain.ErrInvalidInput, address)
	}
	_, err := s.uc.CreateCheckout(context.Background(), subscription.CreateCheckoutInput{UserID: user.ID, ReturnURL: pricingPage, CompletionURL: "https://evil.example/"})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
	assert.Zero(t, s.stripe.Checkouts())
}

func TestCheckoutKeepsTheCustomerAfterAFailure(t *testing.T) {
	s := newSubscriptionTestSetup()
	user := createTestUser(t, s.users)
	s.stripe.CheckoutErr = errors.New("stripe refused")
	for range 2 {
		_, err := s.checkout(user)
		require.Error(t, err)
	}
	assert.Equal(t, 1, s.stripe.Customers())
	assert.NotEmpty(t, s.stored(t, user.ID).ExternalCustomerID)
}

func TestTabsShareOneOpenCheckout(t *testing.T) {
	s := newSubscriptionTestSetup()
	user := createTestUser(t, s.users)
	addresses := make([]string, 5)
	var wg sync.WaitGroup
	for tab := range addresses {
		wg.Go(func() { addresses[tab], _ = s.checkout(user) })
	}
	wg.Wait()
	for _, address := range addresses {
		assert.Equal(t, "https://checkout.stripe.test/cs_1", address)
	}
	assert.Equal(t, 1, s.stripe.Checkouts())
}

func TestPaidCheckoutBlocksAnotherBeforeTheWebhookArrives(t *testing.T) {
	s := newSubscriptionTestSetup()
	user, _ := s.startCheckout(t)
	s.stripe.Pay("cs_1", inStripe("sub_1", "active"))

	_, err := s.checkout(user)

	assert.ErrorIs(t, err, domain.ErrAlreadySubscribed)
	assert.Equal(t, 1, s.stripe.Checkouts())
	assert.True(t, s.stored(t, user.ID).IsActive())
}

func TestCheckoutAfterTheSubscriptionEnded(t *testing.T) {
	s := newSubscriptionTestSetup()
	user, sub := s.startCheckout(t)
	s.stripe.Pay("cs_1", inStripe("sub_1", "canceled"))
	_, err := s.event(sub, "evt_1", "sub_1", time.Now())
	require.NoError(t, err)

	address, err := s.checkout(user)
	require.NoError(t, err)
	assert.Equal(t, "https://checkout.stripe.test/cs_2", address)

	s.stripe.Pay("cs_2", inStripe("sub_2", "active"))
	_, err = s.event(sub, "evt_2", "sub_2", time.Now())
	require.NoError(t, err)
	assert.Equal(t, "sub_2", s.stored(t, user.ID).ExternalSubscriptionID)
	assert.True(t, s.stored(t, user.ID).IsActive())
}

func TestWebhookStatusFollowsStripe(t *testing.T) {
	for status, want := range map[string]struct {
		status domain.SubscriptionStatus
		active bool
	}{
		"active":             {domain.SubscriptionStatusActive, true},
		"trialing":           {domain.SubscriptionStatusActive, true},
		"past_due":           {domain.SubscriptionStatusActive, true},
		"incomplete":         {domain.SubscriptionStatusPending, false},
		"paused":             {domain.SubscriptionStatusPending, false},
		"unpaid":             {domain.SubscriptionStatusCancelled, false},
		"canceled":           {domain.SubscriptionStatusCancelled, false},
		"incomplete_expired": {domain.SubscriptionStatusCancelled, false},
	} {
		t.Run(status, func(t *testing.T) {
			s := newSubscriptionTestSetup()
			user, sub := s.startCheckout(t)
			s.stripe.Pay("cs_1", inStripe("sub_1", status))
			_, err := s.event(sub, "evt_1", "sub_1", time.Now())
			require.NoError(t, err)

			got := s.stored(t, user.ID)
			assert.Equal(t, want.status, got.Status)
			assert.Equal(t, want.active, got.IsActive())
			if want.active {
				assert.Equal(t, periodEnd, got.CurrentPeriodEnd)
				assert.Equal(t, periodEnd.Add(48*time.Hour), got.EntitlementExpiresAt)
				assert.Equal(t, "MONTHLY", got.BillingCycle)
			}
		})
	}
}

func TestWebhooksInAnyOrderEndInTheStateOfStripe(t *testing.T) {
	now := time.Now()
	for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			s := newSubscriptionTestSetup()
			user, sub := s.startCheckout(t)
			s.stripe.Pay("cs_1", inStripe("sub_1", "active"))
			for _, position := range order {
				_, err := s.event(sub, fmt.Sprintf("evt_%d", position), "sub_1", now.Add(time.Duration(position)*time.Second))
				require.NoError(t, err)
				assert.True(t, s.stored(t, user.ID).IsActive())
			}

			s.stripe.Put(inStripe("sub_1", "canceled"))
			_, err := s.event(sub, "evt_late", "sub_1", now.Add(-time.Hour))
			require.NoError(t, err)
			assert.False(t, s.stored(t, user.ID).IsActive())
		})
	}
}

func TestRepeatedWebhookHasNoSecondEffect(t *testing.T) {
	s := newSubscriptionTestSetup()
	_, sub := s.startCheckout(t)
	s.stripe.Pay("cs_1", inStripe("sub_1", "active"))

	first, err := s.event(sub, "evt_1", "sub_1", time.Now())
	require.NoError(t, err)
	second, err := s.event(sub, "evt_1", "sub_1", time.Now())
	require.NoError(t, err)

	assert.True(t, first.Processed)
	assert.False(t, second.Processed)
	require.Len(t, s.notifier.events, 2)
	assert.Equal(t, "subscription.completed", s.notifier.events[1].Type)
}

func TestEndOfAnotherSubscriptionKeepsTheCurrentOne(t *testing.T) {
	s := newSubscriptionTestSetup()
	user, sub := s.startCheckout(t)
	s.stripe.Pay("cs_1", inStripe("sub_1", "active"))
	_, err := s.event(sub, "evt_1", "sub_1", time.Now())
	require.NoError(t, err)

	for number, status := range []string{"canceled", "incomplete", "active"} {
		s.stripe.Put(inStripe("sub_other", status))
		_, err = s.event(sub, fmt.Sprintf("evt_other_%d", number), "sub_other", time.Now())
		require.NoError(t, err)
		assert.True(t, s.stored(t, user.ID).IsActive(), status)
		assert.Equal(t, "sub_1", s.stored(t, user.ID).ExternalSubscriptionID, status)
	}
}

func TestStripeOutageKeepsThePlanAndRetriesTheEvent(t *testing.T) {
	s := newSubscriptionTestSetup()
	user, sub := s.startCheckout(t)
	s.stripe.Pay("cs_1", inStripe("sub_1", "active"))
	_, err := s.event(sub, "evt_1", "sub_1", time.Now())
	require.NoError(t, err)
	before := s.stored(t, user.ID)

	renewed := inStripe("sub_1", "active")
	renewed.PeriodEnd = periodEnd.AddDate(0, 1, 0)
	s.stripe.Put(renewed)
	s.stripe.ReadErr = errors.New("stripe is down")
	_, err = s.event(sub, "evt_2", "sub_1", time.Now())
	require.Error(t, err)
	assert.Equal(t, before, s.stored(t, user.ID))

	s.stripe.ReadErr = nil
	output, err := s.event(sub, "evt_2", "sub_1", time.Now())
	require.NoError(t, err)
	assert.True(t, output.Processed)
	assert.Equal(t, renewed.PeriodEnd, s.stored(t, user.ID).CurrentPeriodEnd)
}

func TestWebhookOfAnUnknownSubscriptionIsAccepted(t *testing.T) {
	s := newSubscriptionTestSetup()
	output, err := s.uc.HandleWebhook(context.Background(), subscription.SubscriptionWebhookInput{EventID: "evt", Event: "customer.subscription.updated", ExternalSubscriptionID: "sub_unknown"})
	require.NoError(t, err)
	assert.True(t, output.Processed)

	_, err = s.uc.HandleWebhook(context.Background(), subscription.SubscriptionWebhookInput{})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
}

func TestGetStatus_Exists(t *testing.T) {
	s := newSubscriptionTestSetup()
	userID := uuid.New()
	now := time.Now()

	sub := &domain.Subscription{
		ID:                 uuid.New(),
		UserID:             userID,
		ExternalCustomerID: "cust_123",
		Status:             domain.SubscriptionStatusActive,
		CurrentPeriodStart: now,
		CurrentPeriodEnd:   now.AddDate(0, 1, 0),
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	require.NoError(t, s.subRepo.Create(context.Background(), sub))

	result, err := s.uc.GetStatus(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, domain.SubscriptionStatusActive, result.Status)
}

func TestGetStatus_NotFound(t *testing.T) {
	s := newSubscriptionTestSetup()
	_, err := s.uc.GetStatus(context.Background(), uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestBillingShowsTheStoredPlanWhenStripeDoesNotAnswer(t *testing.T) {
	s := newSubscriptionTestSetup()
	user, sub := s.startCheckout(t)
	s.stripe.Pay(sub.ExternalCheckoutID, inStripe("sub_1", "active"))
	_, err := s.uc.RefreshBilling(context.Background(), user.ID)
	require.NoError(t, err)

	s.stripe.ReadErr = errors.New("stripe is down")
	billing, err := s.uc.Billing(context.Background(), user.ID)
	require.NoError(t, err)
	assert.Nil(t, billing.Stripe)
	assert.True(t, billing.Stored.IsActive())
	_, err = s.uc.RefreshBilling(context.Background(), user.ID)
	assert.Error(t, err)
	assert.True(t, s.stored(t, user.ID).IsActive())
}
