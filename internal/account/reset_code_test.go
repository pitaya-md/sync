package account_test

import (
	"context"
	"testing"
	"time"

	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/account"
	"github.com/pitaya-md/sync/internal/auth"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newResetAccountService(t *testing.T) (*account.Service, *fake.UserRepository, *fake.UserTokenRepository, *fake.EmailOutboxRepository) {
	t.Helper()
	users := fake.NewUserRepository()
	tokens := fake.NewUserTokenRepository()
	outbox := fake.NewEmailOutboxRepository()
	svc := account.NewService(account.Deps{
		Users:         users,
		Tokens:        tokens,
		RefreshTokens: fake.NewRefreshTokenRepository(),
		Outbox:        outbox,
		Hasher:        auth.NewBcryptHasherWithCost(4),
		Tx:            fake.NewTransactor(),
		PublicURL:     "https://sync.example.com",
		ResetCodeKey:  []byte("0123456789abcdef0123456789abcdef"),
	})
	return svc, users, tokens, outbox
}

func seedResetUser(t *testing.T, users *fake.UserRepository, email string) *domain.User {
	t.Helper()
	now := time.Now()
	user := &domain.User{ID: uuid.New(), Email: email, PasswordHash: "sha256$x", DisplayName: "Lia", Locale: "en", CreatedAt: now, UpdatedAt: now}
	require.NoError(t, users.Create(context.Background(), user))
	return user
}

func latestResetMail(t *testing.T, outbox *fake.EmailOutboxRepository) fakeMail {
	t.Helper()
	pending := outbox.Pending()
	require.NotEmpty(t, pending)
	last := pending[len(pending)-1]
	return fakeMail{Code: last.Data["Code"], Link: last.Data["Link"]}
}

type fakeMail struct {
	Code string
	Link string
}

func TestExchangeResetCodeIssuesResetToken(t *testing.T) {
	svc, users, _, outbox := newResetAccountService(t)
	seedResetUser(t, users, "lia@example.com")
	require.NoError(t, svc.ForgotPassword(context.Background(), "lia@example.com"))
	mail := latestResetMail(t, outbox)
	require.NotEmpty(t, mail.Code)

	exchanged, err := svc.ExchangeResetCode(context.Background(), "lia@example.com", " "+strings.ToLower(mail.Code)+" ")
	require.NoError(t, err)
	assert.NotEmpty(t, exchanged.Token)
	assert.Equal(t, 900, exchanged.ExpiresIn)

	preview, err := svc.PrepareReset(context.Background(), exchanged.Token)
	require.NoError(t, err)
	assert.Equal(t, "lia@example.com", preview.Email)

	_, err = svc.ExchangeResetCode(context.Background(), "lia@example.com", mail.Code)
	assert.ErrorIs(t, err, domain.ErrResetCodeInvalid)
}

func TestExchangeResetCodeRejectsUnknownAndWrongCodes(t *testing.T) {
	svc, users, _, outbox := newResetAccountService(t)
	seedResetUser(t, users, "lia@example.com")
	require.NoError(t, svc.ForgotPassword(context.Background(), "lia@example.com"))
	_ = latestResetMail(t, outbox)

	_, err := svc.ExchangeResetCode(context.Background(), "nobody@example.com", "7F3K-9QXM")
	assert.ErrorIs(t, err, domain.ErrResetCodeInvalid)
	_, err = svc.ExchangeResetCode(context.Background(), "lia@example.com", "0000-0000")
	assert.ErrorIs(t, err, domain.ErrResetCodeInvalid)
}

func TestExchangeResetCodeExhaustsAfterFiveAttempts(t *testing.T) {
	svc, users, _, outbox := newResetAccountService(t)
	seedResetUser(t, users, "lia@example.com")
	require.NoError(t, svc.ForgotPassword(context.Background(), "lia@example.com"))
	mail := latestResetMail(t, outbox)

	for i := 0; i < 5; i++ {
		_, err := svc.ExchangeResetCode(context.Background(), "lia@example.com", "0000-0000")
		assert.ErrorIs(t, err, domain.ErrResetCodeInvalid)
	}
	_, err := svc.ExchangeResetCode(context.Background(), "lia@example.com", mail.Code)
	assert.ErrorIs(t, err, domain.ErrResetCodeInvalid)

	preview, err := svc.PrepareReset(context.Background(), tokenFromLink(mail.Link))
	require.NoError(t, err)
	assert.Equal(t, "lia@example.com", preview.Email)
}

func TestForgotPasswordInvalidatesPreviousResetCode(t *testing.T) {
	svc, users, _, outbox := newResetAccountService(t)
	seedResetUser(t, users, "lia@example.com")
	require.NoError(t, svc.ForgotPassword(context.Background(), "lia@example.com"))
	first := latestResetMail(t, outbox)
	require.NoError(t, svc.ForgotPassword(context.Background(), "lia@example.com"))
	second := latestResetMail(t, outbox)

	_, err := svc.ExchangeResetCode(context.Background(), "lia@example.com", first.Code)
	assert.ErrorIs(t, err, domain.ErrResetCodeInvalid)
	exchanged, err := svc.ExchangeResetCode(context.Background(), "lia@example.com", second.Code)
	require.NoError(t, err)
	assert.NotEmpty(t, exchanged.Token)
}

func TestLinkOfTheOperatorEndsOlderLinksAndDoesNotConfirmTheAddress(t *testing.T) {
	svc, users, _, outbox := newResetAccountService(t)
	user := seedResetUser(t, users, "lia@example.com")
	ctx := context.Background()
	require.NoError(t, svc.ForgotPassword(ctx, "lia@example.com"))
	mail := latestResetMail(t, outbox)

	link, err := svc.CreateResetLink(ctx, " Lia@Example.com ")
	require.NoError(t, err)
	_, err = svc.PrepareReset(ctx, tokenFromLink(mail.Link))
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = svc.ExchangeResetCode(ctx, "lia@example.com", mail.Code)
	require.ErrorIs(t, err, domain.ErrResetCodeInvalid)

	input := account.ResetPasswordInput{Token: tokenFromLink(link), Password: "a new long password"}
	require.NoError(t, svc.ResetPassword(ctx, input))
	require.ErrorIs(t, svc.ResetPassword(ctx, input), domain.ErrNotFound)
	stored, err := users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	assert.Nil(t, stored.EmailVerifiedAt)

	_, err = svc.CreateResetLink(ctx, "nobody@example.com")
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func tokenFromLink(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return u.Query().Get("token")
}
