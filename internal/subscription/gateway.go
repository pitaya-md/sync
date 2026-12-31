package subscription

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type CustomerInput struct {
	UserID uuid.UUID
	Email  string
}

type CheckoutInput struct {
	CustomerID    string
	ExternalID    string
	ReturnURL     string
	CompletionURL string
	Metadata      map[string]string
}

type Checkout struct {
	ID             string
	URL            string
	Open           bool
	SubscriptionID string
}

const (
	stripeStatusActive            = "active"
	stripeStatusTrialing          = "trialing"
	stripeStatusPastDue           = "past_due"
	stripeStatusUnpaid            = "unpaid"
	stripeStatusCanceled          = "canceled"
	stripeStatusIncompleteExpired = "incomplete_expired"
)

type StripeSubscription struct {
	ID          string
	CustomerID  string
	Status      string
	PriceID     string
	Frequency   string
	PeriodStart time.Time
	PeriodEnd   time.Time
	EndedAt     time.Time
}

func (s *StripeSubscription) GrantsAccess() bool {
	switch s.Status {
	case stripeStatusActive, stripeStatusTrialing, stripeStatusPastDue:
		return true
	default:
		return false
	}
}

func (s *StripeSubscription) Ended() bool {
	return s.Status == stripeStatusCanceled || s.Status == stripeStatusIncompleteExpired
}

type Gateway interface {
	CreateCustomer(ctx context.Context, input CustomerInput) (customerID string, err error)
	CreateSubscriptionCheckout(ctx context.Context, input CheckoutInput) (*Checkout, error)
	GetCheckout(ctx context.Context, id string) (*Checkout, error)
	GetSubscription(ctx context.Context, id string) (*StripeSubscription, error)
}
