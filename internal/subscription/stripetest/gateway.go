package stripetest

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/subscription"
)

type Gateway struct {
	mu            sync.Mutex
	customers     int
	checkouts     map[string]subscription.Checkout
	subscriptions map[string]subscription.StripeSubscription

	CheckoutErr  error
	ReadErr      error
	CancelErr    error
	LastCheckout subscription.CheckoutInput
	LastPortal   subscription.PortalInput
	CardUpdates  []string
	Invoices     map[string]subscription.PaidInvoice
}

func NewGateway() *Gateway {
	return &Gateway{
		checkouts:     make(map[string]subscription.Checkout),
		subscriptions: make(map[string]subscription.StripeSubscription),
		Invoices:      make(map[string]subscription.PaidInvoice),
	}
}

func (g *Gateway) CreateCustomer(context.Context, subscription.CustomerInput) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.customers++
	return fmt.Sprintf("cus_%d", g.customers), nil
}

func (g *Gateway) CreateSubscriptionCheckout(_ context.Context, input subscription.CheckoutInput) (*subscription.Checkout, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.CheckoutErr != nil {
		return nil, g.CheckoutErr
	}
	g.LastCheckout = input
	id := fmt.Sprintf("cs_%d", len(g.checkouts)+1)
	checkout := subscription.Checkout{ID: id, URL: "https://checkout.stripe.test/" + id, Open: true}
	g.checkouts[id] = checkout
	return &checkout, nil
}

func (g *Gateway) GetCheckout(_ context.Context, id string) (*subscription.Checkout, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return read(g.ReadErr, g.checkouts, id)
}

func (g *Gateway) ExpireCheckout(_ context.Context, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	found, ok := g.checkouts[id]
	if !ok || !found.Open {
		return errors.New("the checkout is not open")
	}
	found.Open = false
	g.checkouts[id] = found
	return nil
}

func (g *Gateway) GetSubscription(_ context.Context, id string) (*subscription.StripeSubscription, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return read(g.ReadErr, g.subscriptions, id)
}

func (g *Gateway) CancelSubscription(_ context.Context, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.CancelErr != nil {
		return g.CancelErr
	}
	found, ok := g.subscriptions[id]
	if !ok {
		return domain.ErrNotFound
	}
	found.Status = "canceled"
	g.subscriptions[id] = found
	return nil
}

func (g *Gateway) UseCustomerCard(_ context.Context, _, subscriptionID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.CardUpdates = append(g.CardUpdates, subscriptionID)
	return nil
}

func (g *Gateway) InvoicePaidBy(_ context.Context, paymentIntentID string) (*subscription.PaidInvoice, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return read(g.ReadErr, g.Invoices, paymentIntentID)
}

func (g *Gateway) CreatePortal(_ context.Context, input subscription.PortalInput) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.LastPortal = input
	return "https://billing.stripe.test/" + string(input.Action), nil
}

func read[T any](readErr error, stored map[string]T, id string) (*T, error) {
	if readErr != nil {
		return nil, readErr
	}
	found, ok := stored[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &found, nil
}

func (g *Gateway) Pay(checkoutID string, paid subscription.StripeSubscription) {
	g.Put(paid)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.checkouts[checkoutID] = subscription.Checkout{ID: checkoutID, SubscriptionID: paid.ID}
}

func (g *Gateway) Put(current subscription.StripeSubscription) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.subscriptions[current.ID] = current
}

func (g *Gateway) Customers() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.customers
}

func (g *Gateway) Checkouts() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.checkouts)
}
