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
	ExpireCheckoutSession(ctx context.Context, id string) error
	GetSubscription(ctx context.Context, id string) (*stripe.Subscription, error)
	UpdateSubscription(ctx context.Context, id string, params *stripe.SubscriptionUpdateParams) error
	CancelSubscription(ctx context.Context, id string) error
	GetCustomer(ctx context.Context, id string) (*stripe.Customer, error)
	ListInvoicePayments(ctx context.Context, params *stripe.InvoicePaymentListParams) ([]*stripe.InvoicePayment, error)
	CreatePortalSession(ctx context.Context, params *stripe.BillingPortalSessionCreateParams) (*stripe.BillingPortalSession, error)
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

func (api sdkAPI) ExpireCheckoutSession(ctx context.Context, id string) error {
	_, err := api.client.V1CheckoutSessions.Expire(ctx, id, nil)
	return err
}

func (api sdkAPI) GetSubscription(ctx context.Context, id string) (*stripe.Subscription, error) {
	params := &stripe.SubscriptionRetrieveParams{}
	params.AddExpand("items.data.price.currency_options")
	return api.client.V1Subscriptions.Retrieve(ctx, id, params)
}

func (api sdkAPI) UpdateSubscription(ctx context.Context, id string, params *stripe.SubscriptionUpdateParams) error {
	_, err := api.client.V1Subscriptions.Update(ctx, id, params)
	return err
}

func (api sdkAPI) CancelSubscription(ctx context.Context, id string) error {
	_, err := api.client.V1Subscriptions.Cancel(ctx, id, nil)
	return err
}

func (api sdkAPI) GetCustomer(ctx context.Context, id string) (*stripe.Customer, error) {
	return api.client.V1Customers.Retrieve(ctx, id, nil)
}

func (api sdkAPI) ListInvoicePayments(ctx context.Context, params *stripe.InvoicePaymentListParams) ([]*stripe.InvoicePayment, error) {
	var payments []*stripe.InvoicePayment
	for payment, err := range api.client.V1InvoicePayments.List(ctx, params).All(ctx) {
		if err != nil {
			return nil, err
		}
		payments = append(payments, payment)
	}
	return payments, nil
}

func (api sdkAPI) CreatePortalSession(ctx context.Context, params *stripe.BillingPortalSessionCreateParams) (*stripe.BillingPortalSession, error) {
	return api.client.V1BillingPortalSessions.Create(ctx, params)
}

type Client struct {
	priceID string
	api     stripeAPI
}

func NewClient(secretKey string, priceID string) *Client {
	return NewClientAt(stripe.APIURL, secretKey, priceID)
}

func NewClientAt(address, secretKey, priceID string) *Client {
	backends := stripe.NewBackendsWithConfig(&stripe.BackendConfig{
		URL:               stripe.String(address),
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
		AdaptivePricing:    &stripe.CheckoutSessionCreateAdaptivePricingParams{Enabled: stripe.Bool(false)},
		Metadata:           metadata,
		Mode:               stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		PaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		SuccessURL:         stripe.String(successURL),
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

func (c *Client) ExpireCheckout(ctx context.Context, id string) error {
	if err := c.api.ExpireCheckoutSession(ctx, id); err != nil {
		return fmt.Errorf("expire stripe checkout session: %w", err)
	}
	return nil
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
	if subscription.CancelAtPeriodEnd {
		found.EndsAt = periodEnd
	} else {
		found.EndsAt = stripeUnixTime(subscription.CancelAt)
	}
	if subscription.LatestInvoice != nil {
		found.LatestInvoiceID = subscription.LatestInvoice.ID
	}
	setPrice(found, subscription)
	if found.GrantsAccess() && found.PeriodEnd.IsZero() {
		return nil, fmt.Errorf("stripe subscription %s has no billing period", id)
	}
	return found, nil
}

func setPrice(found *StripeSubscription, subscription *stripe.Subscription) {
	if subscription.Items == nil || len(subscription.Items.Data) != 1 {
		return
	}
	item := subscription.Items.Data[0]
	price := item.Price
	if price == nil || price.Recurring == nil {
		return
	}
	unit := price.UnitAmount
	if price.Currency != subscription.Currency {
		option := price.CurrencyOptions[string(subscription.Currency)]
		if option == nil {
			return
		}
		unit = option.UnitAmount
	}
	found.Amount = unit * item.Quantity
	found.Currency = string(subscription.Currency)
	found.Interval = string(price.Recurring.Interval)
	found.IntervalCount = price.Recurring.IntervalCount
}

func (c *Client) CancelSubscription(ctx context.Context, id string) error {
	if err := c.api.CancelSubscription(ctx, id); err != nil {
		return fmt.Errorf("cancel stripe subscription: %w", err)
	}
	return nil
}

func (c *Client) UseCustomerCard(ctx context.Context, customerID, subscriptionID string) error {
	customer, err := c.api.GetCustomer(ctx, customerID)
	if err != nil {
		return stripeReadError("customer", err)
	}
	subscription, err := c.api.GetSubscription(ctx, subscriptionID)
	if err != nil {
		return stripeReadError("subscription", err)
	}
	if customer.InvoiceSettings == nil || customer.InvoiceSettings.DefaultPaymentMethod == nil || subscription.DefaultPaymentMethod == nil {
		return nil
	}
	card := customer.InvoiceSettings.DefaultPaymentMethod.ID
	if subscription.DefaultPaymentMethod.ID == card || subscription.Status == stripeStatusCanceled || subscription.Status == stripeStatusIncompleteExpired {
		return nil
	}
	if err := c.api.UpdateSubscription(ctx, subscriptionID, &stripe.SubscriptionUpdateParams{DefaultPaymentMethod: stripe.String(card)}); err != nil {
		return fmt.Errorf("update card of stripe subscription: %w", err)
	}
	return nil
}

func (c *Client) InvoicePaidBy(ctx context.Context, paymentIntentID string) (*PaidInvoice, error) {
	params := &stripe.InvoicePaymentListParams{
		Payment: &stripe.InvoicePaymentListPaymentParams{
			Type:          stripe.String(string(stripe.InvoicePaymentPaymentTypePaymentIntent)),
			PaymentIntent: stripe.String(paymentIntentID),
		},
		Status: stripe.String("paid"),
	}
	params.AddExpand("data.invoice")
	payments, err := c.api.ListInvoicePayments(ctx, params)
	if err != nil {
		return nil, stripeReadError("invoice payments", err)
	}
	for _, payment := range payments {
		invoice := payment.Invoice
		if invoice == nil || invoice.Parent == nil || invoice.Parent.SubscriptionDetails == nil {
			continue
		}
		if id := stripeSubscriptionID(invoice.Parent.SubscriptionDetails.Subscription); id != "" {
			return &PaidInvoice{ID: invoice.ID, SubscriptionID: id}, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (c *Client) CreatePortal(ctx context.Context, input PortalInput) (string, error) {
	params := &stripe.BillingPortalSessionCreateParams{
		Customer:  stripe.String(input.CustomerID),
		ReturnURL: stripe.String(input.ReturnURL),
	}
	backToSite := &stripe.BillingPortalSessionCreateFlowDataAfterCompletionParams{
		Type:     stripe.String("redirect"),
		Redirect: &stripe.BillingPortalSessionCreateFlowDataAfterCompletionRedirectParams{ReturnURL: stripe.String(input.ReturnURL)},
	}
	switch input.Action {
	case PortalCard:
		params.FlowData = &stripe.BillingPortalSessionCreateFlowDataParams{
			Type:            stripe.String("payment_method_update"),
			AfterCompletion: backToSite,
		}
	case PortalCancel:
		params.FlowData = &stripe.BillingPortalSessionCreateFlowDataParams{
			Type:            stripe.String("subscription_cancel"),
			AfterCompletion: backToSite,
			SubscriptionCancel: &stripe.BillingPortalSessionCreateFlowDataSubscriptionCancelParams{
				Subscription: stripe.String(input.SubscriptionID),
			},
		}
	}
	session, err := c.api.CreatePortalSession(ctx, params)
	if err != nil {
		return "", fmt.Errorf("create stripe portal session: %w", err)
	}
	return session.URL, nil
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
