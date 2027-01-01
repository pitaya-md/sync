package subscription

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	stripe "github.com/stripe/stripe-go/v86"
)

type fakeStripeAPI struct {
	stripeAPI
	customerParams *stripe.CustomerCreateParams
	checkoutParams *stripe.CheckoutSessionCreateParams
	customer       *stripe.Customer
	session        *stripe.CheckoutSession
	subscription   *stripe.Subscription
	err            error
}

func (api *fakeStripeAPI) CreateCustomer(_ context.Context, params *stripe.CustomerCreateParams) (*stripe.Customer, error) {
	api.customerParams = params
	if api.err != nil {
		return nil, api.err
	}
	return api.customer, nil
}

func (api *fakeStripeAPI) CreateCheckoutSession(_ context.Context, params *stripe.CheckoutSessionCreateParams) (*stripe.CheckoutSession, error) {
	api.checkoutParams = params
	if api.err != nil {
		return nil, api.err
	}
	return api.session, nil
}

func (api *fakeStripeAPI) ExpireCheckoutSession(context.Context, string) error {
	return nil
}

func (api *fakeStripeAPI) GetCheckoutSession(context.Context, string) (*stripe.CheckoutSession, error) {
	return api.session, api.err
}

func (api *fakeStripeAPI) GetSubscription(context.Context, string) (*stripe.Subscription, error) {
	return api.subscription, api.err
}

func TestReadsMissingAndUnusableObjects(t *testing.T) {
	missing := newClientWithAPI("price_123", &fakeStripeAPI{err: &stripe.Error{Code: stripe.ErrorCodeResourceMissing}})
	_, err := missing.GetSubscription(context.Background(), "sub_1")
	assert.ErrorIs(t, err, domain.ErrNotFound)
	_, err = missing.GetCheckout(context.Background(), "cs_1")
	assert.ErrorIs(t, err, domain.ErrNotFound)

	withoutPeriod := newClientWithAPI("price_123", &fakeStripeAPI{subscription: &stripe.Subscription{ID: "sub_1", Status: stripe.SubscriptionStatusActive}})
	_, err = withoutPeriod.GetSubscription(context.Background(), "sub_1")
	assert.Error(t, err)
}

func TestCreateCustomer(t *testing.T) {
	userID := uuid.New()
	api := &fakeStripeAPI{
		customer: &stripe.Customer{ID: "cus_123"},
	}
	client := newClientWithAPI("price_123", api)

	customerID, err := client.CreateCustomer(context.Background(), CustomerInput{
		UserID: userID,
		Email:  "user@example.com",
	})

	require.NoError(t, err)
	assert.Equal(t, "cus_123", customerID)
	require.NotNil(t, api.customerParams)
	assert.Equal(t, "user@example.com", *api.customerParams.Email)
	assert.Equal(t, userID.String(), api.customerParams.Metadata["pitaya_user_id"])
}

func TestCreateCustomerRejectsMissingEmail(t *testing.T) {
	client := newClientWithAPI("price_123", &fakeStripeAPI{})

	_, err := client.CreateCustomer(context.Background(), CustomerInput{
		UserID: uuid.New(),
	})

	assert.ErrorIs(t, err, domain.ErrInvalidInput)
}

func TestCreateSubscriptionCheckout(t *testing.T) {
	api := &fakeStripeAPI{
		session: &stripe.CheckoutSession{
			ID:  "cs_123",
			URL: "https://checkout.stripe.com/c/pay/cs_123",
		},
	}
	client := newClientWithAPI("price_123", api)

	checkout, err := client.CreateSubscriptionCheckout(context.Background(), CheckoutInput{
		CustomerID:    "cus_123",
		ExternalID:    "local-subscription-id",
		ReturnURL:     "https://app.pitaya.local/settings",
		CompletionURL: "https://app.pitaya.local/settings?checkout=success",
		Metadata: map[string]string{
			"user_id": "user-id",
		},
	})

	require.NoError(t, err)
	assert.Equal(t, "cs_123", checkout.ID)
	assert.Equal(t, "https://checkout.stripe.com/c/pay/cs_123", checkout.URL)
	require.NotNil(t, api.checkoutParams)
	assert.Equal(t, "https://app.pitaya.local/settings", *api.checkoutParams.CancelURL)
	assert.Equal(t, "https://app.pitaya.local/settings?checkout=success", *api.checkoutParams.SuccessURL)
	assert.Equal(t, "local-subscription-id", *api.checkoutParams.ClientReferenceID)
	assert.Equal(t, []*string{stripe.String("card")}, api.checkoutParams.PaymentMethodTypes)
	assert.False(t, *api.checkoutParams.AdaptivePricing.Enabled)
	assert.Equal(t, "cus_123", *api.checkoutParams.Customer)
	assert.Equal(t, string(stripe.CheckoutSessionModeSubscription), *api.checkoutParams.Mode)
	require.Len(t, api.checkoutParams.LineItems, 1)
	assert.Equal(t, "price_123", *api.checkoutParams.LineItems[0].Price)
	assert.Equal(t, int64(1), *api.checkoutParams.LineItems[0].Quantity)
	assert.Equal(t, "user-id", api.checkoutParams.Metadata["user_id"])
	assert.Equal(t, "local-subscription-id", api.checkoutParams.Metadata["subscription_id"])
	require.NotNil(t, api.checkoutParams.SubscriptionData)
	assert.Equal(t, "local-subscription-id", api.checkoutParams.SubscriptionData.Metadata["subscription_id"])
}

func TestCreateSubscriptionCheckoutUsesReturnURLAsSuccessFallback(t *testing.T) {
	api := &fakeStripeAPI{
		session: &stripe.CheckoutSession{
			ID:  "cs_123",
			URL: "https://checkout.stripe.com/c/pay/cs_123",
		},
	}
	client := newClientWithAPI("price_123", api)

	_, err := client.CreateSubscriptionCheckout(context.Background(), CheckoutInput{
		CustomerID: "cus_123",
		ExternalID: "local-subscription-id",
		ReturnURL:  "https://app.pitaya.local/settings",
	})

	require.NoError(t, err)
	assert.Equal(t, "https://app.pitaya.local/settings", *api.checkoutParams.SuccessURL)
}
