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
	stripeStatusPaused            = "paused"
	stripeStatusIncomplete        = "incomplete"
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

	EndsAt          time.Time
	Amount          int64
	Currency        string
	Interval        string
	IntervalCount   int64
	LatestInvoiceID string
}

func (s *StripeSubscription) PaymentProblem() bool {
	switch s.Status {
	case stripeStatusPastDue, stripeStatusUnpaid, stripeStatusIncomplete, stripeStatusPaused:
		return true
	default:
		return false
	}
}

type PortalAction string

const (
	PortalCard     PortalAction = "card"
	PortalInvoices PortalAction = "invoices"
	PortalCancel   PortalAction = "cancel"
)

type PortalInput struct {
	CustomerID     string
	SubscriptionID string
	Action         PortalAction
	ReturnURL      string
}

type PaidInvoice struct {
	ID             string
	SubscriptionID string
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
	ExpireCheckout(ctx context.Context, id string) error
	GetSubscription(ctx context.Context, id string) (*StripeSubscription, error)
	CancelSubscription(ctx context.Context, id string) error
	UseCustomerCard(ctx context.Context, customerID, subscriptionID string) error
	InvoicePaidBy(ctx context.Context, paymentIntentID string) (*PaidInvoice, error)
	CreatePortal(ctx context.Context, input PortalInput) (url string, err error)
}
