package subscription

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/devops"
	"github.com/pitaya-md/sync/internal/domain"
)

const defaultSubscriptionRenewalGrace = 48 * time.Hour

type Service struct {
	tx           Transactor
	subs         SubscriptionRepository
	gateway      Gateway
	users        UserRepository
	devops       devops.Notifier
	planProduct  string
	site         domain.SiteURL
	renewalGrace time.Duration
	userLocks    sync.Map
	now          func() time.Time
}

type Deps struct {
	Subscriptions SubscriptionRepository
	Gateway       Gateway
	Users         UserRepository
	PlanProduct   string
	SiteURL       domain.SiteURL
	RenewalGrace  time.Duration
	DevOps        devops.Notifier
	Tx            Transactor
}

type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

func NewService(d Deps) *Service {
	renewalGrace := d.RenewalGrace
	if renewalGrace <= 0 {
		renewalGrace = defaultSubscriptionRenewalGrace
	}
	return &Service{
		tx:           d.Tx,
		subs:         d.Subscriptions,
		gateway:      d.Gateway,
		users:        d.Users,
		devops:       d.DevOps,
		planProduct:  d.PlanProduct,
		site:         d.SiteURL,
		renewalGrace: renewalGrace,
		now:          time.Now,
	}
}

type CreateCheckoutInput struct {
	UserID        uuid.UUID
	ReturnURL     string
	CompletionURL string
}

type CreateCheckoutOutput struct {
	CheckoutURL string
}

type SubscriptionWebhookInput struct {
	EventID                string
	Event                  string
	ExternalSubscriptionID string
	ExternalCheckoutID     string
	ExternalID             string
	ExternalCustomerID     string
	PaidBackIntentID       string
	CardChanged            bool
	OccurredAt             time.Time
}

type SubscriptionWebhookOutput struct {
	Processed bool
	UserID    uuid.UUID
}

func (s *Service) CheckActive(ctx context.Context, userID uuid.UUID) error {
	sub, err := s.subs.GetByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrSubscriptionRequired
		}
		return err
	}
	if !sub.IsActiveAt(s.now()) {
		return sub.AccessError()
	}
	return nil
}

func (s *Service) lockUser(userID uuid.UUID) func() {
	value, _ := s.userLocks.LoadOrStore(userID, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	lock.Lock()
	return lock.Unlock
}

func (s *Service) runInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if s.tx == nil {
		return fn(ctx)
	}
	return s.tx.RunInTx(ctx, fn)
}

func (s *Service) GetStatus(ctx context.Context, userID uuid.UUID) (*domain.Subscription, error) {
	sub, err := s.subs.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return sub, nil
}

func (s *Service) findSubscriptionForWebhook(ctx context.Context, input SubscriptionWebhookInput) (*domain.Subscription, error) {
	if id, err := uuid.Parse(input.ExternalID); err == nil {
		if sub, err := s.subs.GetByID(ctx, id); err == nil {
			return sub, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	if input.ExternalSubscriptionID != "" {
		if sub, err := s.subs.GetByExternalSubscriptionID(ctx, input.ExternalSubscriptionID); err == nil {
			return sub, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	if input.ExternalCheckoutID != "" {
		if sub, err := s.subs.GetByExternalCheckoutID(ctx, input.ExternalCheckoutID); err == nil {
			return sub, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	if input.ExternalCustomerID != "" {
		return s.subs.GetByExternalCustomerID(ctx, input.ExternalCustomerID)
	}
	return nil, domain.ErrNotFound
}

func (s *Service) notifyDevOps(ctx context.Context, event devops.Event) {
	if s.devops == nil {
		return
	}
	_ = s.devops.Notify(ctx, event)
}

func setDevOpsField(fields map[string]string, key string, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	fields[key] = value
}

func formatDevOpsTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
