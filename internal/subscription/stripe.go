package subscription

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	stripe "github.com/stripe/stripe-go/v86"
)

const stripeRequestTimeout = 8 * time.Second

type stripeAPI interface {
	CreateCustomer(ctx context.Context, params *stripe.CustomerCreateParams) (*stripe.Customer, error)
	CreateCheckoutSession(ctx context.Context, params *stripe.CheckoutSessionCreateParams) (*stripe.CheckoutSession, error)
	GetCheckoutSession(ctx context.Context, id string) (*stripe.CheckoutSession, error)
	GetSubscription(ctx context.Context, id string) (*stripe.Subscription, error)
}

type sdkAPI struct {
	client *stripe.Client
}

func (api sdkAPI) CreateCustomer(ctx context.Context, params *stripe.CustomerCreateParams) (*stripe.Customer, error) {
	return api.client.V1Customers.Create(ctx, params)
}

func (api sdkAPI) CreateCheckoutSession(ctx context.Context, params *stripe.CheckoutSessionCreateParams) (*stripe.CheckoutSession, error) {
	return api.client.V1CheckoutSessions.Create(ctx, params)
}

func (api sdkAPI) GetCheckoutSession(ctx context.Context, id string) (*stripe.CheckoutSession, error) {
	return api.client.V1CheckoutSessions.Retrieve(ctx, id, nil)
}

func (api sdkAPI) GetSubscription(ctx context.Context, id string) (*stripe.Subscription, error) {
	return api.client.V1Subscriptions.Retrieve(ctx, id, nil)
}

type Client struct {
	priceID string
	api     stripeAPI
}

func NewClient(secretKey string, priceID string) *Client {
	backends := stripe.NewBackendsWithConfig(&stripe.BackendConfig{
		HTTPClient:        &http.Client{Timeout: stripeRequestTimeout},
		MaxNetworkRetries: stripe.Int64(1),
	})
	return &Client{
		priceID: strings.TrimSpace(priceID),
		api:     sdkAPI{client: stripe.NewClient(strings.TrimSpace(secretKey), stripe.WithBackends(backends))},
	}
}

func newClientWithAPI(priceID string, api stripeAPI) *Client {
	return &Client{priceID: strings.TrimSpace(priceID), api: api}
}

func (c *Client) CreateCustomer(ctx context.Context, input CustomerInput) (string, error) {
	email := strings.TrimSpace(input.Email)
	if email == "" {
		return "", domain.ErrInvalidInput
	}
	params := &stripe.CustomerCreateParams{
		Email: stripe.String(email),
		Metadata: map[string]string{
			"pitaya_user_id": input.UserID.String(),
		},
	}
	params.SetIdempotencyKey(customerIdempotencyKey(input.UserID, email))
	customer, err := c.api.CreateCustomer(ctx, params)
	if err != nil {
		return "", fmt.Errorf("create stripe customer: %w", err)
	}
	if customer.ID == "" {
		return "", fmt.Errorf("stripe customer response missing id")
	}
	return customer.ID, nil
}

func (c *Client) CreateSubscriptionCheckout(ctx context.Context, input CheckoutInput) (*Checkout, error) {
	if c.priceID == "" || strings.TrimSpace(input.CustomerID) == "" || strings.TrimSpace(input.ExternalID) == "" || strings.TrimSpace(input.ReturnURL) == "" {
		return nil, domain.ErrInvalidInput
	}

	successURL := strings.TrimSpace(input.CompletionURL)
	if successURL == "" {
		successURL = strings.TrimSpace(input.ReturnURL)
	}
	metadata := cloneMetadata(input.Metadata)
	metadata["subscription_id"] = strings.TrimSpace(input.ExternalID)

	session, err := c.api.CreateCheckoutSession(ctx, &stripe.CheckoutSessionCreateParams{
		CancelURL:         stripe.String(strings.TrimSpace(input.ReturnURL)),
		ClientReferenceID: stripe.String(strings.TrimSpace(input.ExternalID)),
		Customer:          stripe.String(strings.TrimSpace(input.CustomerID)),
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{
			{
				Price:    stripe.String(c.priceID),
				Quantity: stripe.Int64(1),
			},
		},
		Metadata:   metadata,
		Mode:       stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		SuccessURL: stripe.String(successURL),
		SubscriptionData: &stripe.CheckoutSessionCreateSubscriptionDataParams{
			Metadata: metadata,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create stripe checkout session: %w", err)
	}
	if session.ID == "" || session.URL == "" {
		return nil, fmt.Errorf("stripe checkout session response missing id or url")
	}
	return &Checkout{ID: session.ID, URL: session.URL, Open: true}, nil
}

func (c *Client) GetCheckout(ctx context.Context, id string) (*Checkout, error) {
	session, err := c.api.GetCheckoutSession(ctx, id)
	if err != nil {
		return nil, stripeReadError("checkout session", err)
	}
	return &Checkout{
		ID:             session.ID,
		URL:            session.URL,
		Open:           session.Status == stripe.CheckoutSessionStatusOpen && session.URL != "",
		SubscriptionID: stripeSubscriptionID(session.Subscription),
	}, nil
}

func (c *Client) GetSubscription(ctx context.Context, id string) (*StripeSubscription, error) {
	subscription, err := c.api.GetSubscription(ctx, id)
	if err != nil {
		return nil, stripeReadError("subscription", err)
	}
	periodStart, periodEnd, frequency, priceID := stripeSubscriptionPeriod(subscription)
	found := &StripeSubscription{
		ID:          subscription.ID,
		CustomerID:  stripeCustomerID(subscription.Customer),
		Status:      string(subscription.Status),
		PriceID:     priceID,
		Frequency:   frequency,
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
		EndedAt:     stripeUnixTime(subscription.EndedAt),
	}
	if found.GrantsAccess() && found.PeriodEnd.IsZero() {
		return nil, fmt.Errorf("stripe subscription %s has no billing period", id)
	}
	return found, nil
}

func stripeReadError(object string, err error) error {
	var stripeErr *stripe.Error
	if errors.As(err, &stripeErr) && stripeErr.Code == stripe.ErrorCodeResourceMissing {
		return fmt.Errorf("read stripe %s: %w", object, domain.ErrNotFound)
	}
	return fmt.Errorf("read stripe %s: %w", object, err)
}

func customerIdempotencyKey(userID uuid.UUID, email string) string {
	sum := sha256.Sum256([]byte(email))
	return "pitaya-customer-" + userID.String() + "-" + hex.EncodeToString(sum[:8])
}

func stripeSubscriptionPeriod(subscription *stripe.Subscription) (time.Time, time.Time, string, string) {
	if subscription.Items == nil {
		return time.Time{}, time.Time{}, "", ""
	}
	for _, item := range subscription.Items.Data {
		if item == nil {
			continue
		}
		frequency := ""
		priceID := ""
		if item.Price != nil {
			priceID = item.Price.ID
			if item.Price.Recurring != nil {
				frequency = stripeRecurringFrequency(item.Price.Recurring.Interval, item.Price.Recurring.IntervalCount)
			}
		}
		return stripeUnixTime(item.CurrentPeriodStart), stripeUnixTime(item.CurrentPeriodEnd), frequency, priceID
	}
	return time.Time{}, time.Time{}, "", ""
}

func stripeRecurringFrequency(interval stripe.PriceRecurringInterval, count int64) string {
	switch interval {
	case stripe.PriceRecurringIntervalWeek:
		if count == 1 {
			return "WEEKLY"
		}
	case stripe.PriceRecurringIntervalMonth:
		switch count {
		case 1:
			return "MONTHLY"
		case 3:
			return "QUARTERLY"
		case 6:
			return "SEMIANNUALLY"
		}
	case stripe.PriceRecurringIntervalYear:
		if count == 1 {
			return "ANNUALLY"
		}
	}
	return ""
}

func cloneMetadata(metadata map[string]string) map[string]string {
	cloned := make(map[string]string, len(metadata)+1)
	for key, value := range metadata {
		if strings.TrimSpace(key) == "" {
			continue
		}
		cloned[key] = value
	}
	return cloned
}
