//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/pitaya-md/sync/internal/subscription"
	"github.com/pitaya-md/sync/internal/subscription/stripetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionAcrossInstances(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, _ := seedVault(t, pool)
	subs := postgres.NewSubscriptionRepository(pool)
	stripe := stripetest.NewGateway()
	instances := make([]*subscription.Service, 2)
	for number := range instances {
		instances[number] = subscription.NewService(subscription.Deps{
			Subscriptions: subs, Gateway: stripe, Users: postgres.NewUserRepository(pool),
			Tx: postgres.NewTransactor(pool), SiteURL: "https://site.pitaya.local",
		})
	}

	var wg sync.WaitGroup
	addresses := make([]string, len(instances))
	for number, instance := range instances {
		wg.Go(func() {
			output, err := instance.CreateCheckout(ctx, subscription.CreateCheckoutInput{UserID: userID, ReturnURL: "https://site.pitaya.local/pricing"})
			if assert.NoError(t, err) {
				addresses[number] = output.CheckoutURL
			}
		})
	}
	wg.Wait()
	assert.Equal(t, addresses[0], addresses[1])
	assert.Equal(t, 1, stripe.Checkouts())
	assert.Equal(t, 1, stripe.Customers())

	externalID := "sub_" + uuid.NewString()
	stripe.Pay("cs_1", subscription.StripeSubscription{ID: externalID, Status: "active", PeriodStart: time.Now(), PeriodEnd: time.Now().AddDate(0, 1, 0)})
	sub, err := subs.GetByUserID(ctx, userID)
	require.NoError(t, err)
	event := subscription.SubscriptionWebhookInput{EventID: "evt_" + uuid.NewString(), Event: "customer.subscription.created", ExternalSubscriptionID: externalID, ExternalID: sub.ID.String()}
	processed := make([]bool, len(instances))
	for number, instance := range instances {
		wg.Go(func() {
			output, err := instance.HandleWebhook(ctx, event)
			if assert.NoError(t, err) {
				processed[number] = output.Processed
			}
		})
	}
	wg.Wait()
	assert.ElementsMatch(t, []bool{true, false}, processed)

	stored, err := subs.GetByUserID(ctx, userID)
	require.NoError(t, err)
	assert.True(t, stored.IsActive())
}

func TestReadingThePlanDoesNotWaitForAChangeInStripe(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	userID, _ := seedVault(t, pool)
	subs := postgres.NewSubscriptionRepository(pool)
	service := subscription.NewService(subscription.Deps{
		Subscriptions: subs, Gateway: stripetest.NewGateway(), Users: postgres.NewUserRepository(pool),
		Tx: postgres.NewTransactor(pool), SiteURL: "https://site.pitaya.local",
	})
	_, err := service.CreateCheckout(ctx, subscription.CreateCheckoutInput{UserID: userID, ReturnURL: "https://site.pitaya.local/pricing"})
	require.NoError(t, err)
	stored, err := subs.GetByUserID(ctx, userID)
	require.NoError(t, err)

	require.NoError(t, postgres.NewTransactor(pool).RunInTx(ctx, func(locked context.Context) error {
		_, err := subs.GetForUpdate(locked, stored.ID)
		require.NoError(t, err)
		_, err = service.Billing(ctx, userID)
		require.NoError(t, err)
		_, err = service.GetStatus(ctx, userID)
		return err
	}))
}
