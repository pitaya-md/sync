package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/auth"
	"github.com/pitaya-md/sync/internal/devops"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type signUpMailer struct {
	sent []domain.OutboxEmail
	fail error
}

func (m *signUpMailer) Send(_ context.Context, email domain.OutboxEmail) error {
	if m.fail != nil {
		return m.fail
	}
	m.sent = append(m.sent, email)
	return nil
}

type signUp struct {
	t      *testing.T
	svc    *auth.Service
	users  *fake.UserRepository
	mailer *signUpMailer
	now    time.Time
}

func newSignUp(t *testing.T) *signUp {
	s := &signUp{t: t, users: fake.NewUserRepository(), mailer: &signUpMailer{}, now: time.Now()}
	s.svc = auth.NewService(auth.Deps{
		Users: s.users, Tx: fake.NewTransactor(), Hasher: auth.NewBcryptHasherWithCost(4), DevOps: devops.NewNoopNotifier(),
		Registration: auth.RegistrationCodes{
			Required: true, Mailer: s.mailer, Key: []byte("a key of the test with 32 letters"), PublicURL: "https://sync.example.com",
			Codes: fake.NewRegistrationCodeRepository().WithClock(func() time.Time { return s.now }),
		},
	})
	return s
}

func (s *signUp) send(email string) (string, error) {
	if err := s.svc.SendRegistrationCode(context.Background(), email, "en"); err != nil {
		return "", err
	}
	return s.mailer.sent[len(s.mailer.sent)-1].Data["Code"], nil
}

func (s *signUp) register(email, code string) error {
	_, err := s.svc.Register(context.Background(), auth.RegisterInput{Email: email, Password: "password123", DisplayName: "Ana", Code: code})
	return err
}

func (s *signUp) wrong(code string) string {
	if code[0] == '0' {
		return "1" + code[1:]
	}
	return "0" + code[1:]
}

func TestRegisterNeedsTheCodeOfItsOwnEmail(t *testing.T) {
	s := newSignUp(t)
	require.ErrorIs(t, s.register("ana@example.com", ""), domain.ErrEmailCodeRequired)
	require.ErrorIs(t, s.register("ana@example.com", "7F3K-9QXM"), domain.ErrEmailCodeInvalid)

	code, err := s.send("Ana@example.com")
	require.NoError(t, err)
	require.ErrorIs(t, s.register("bia@example.com", code), domain.ErrEmailCodeInvalid)
	require.NoError(t, s.register("ana@example.com", " "+code))
	user, err := s.users.GetByEmail(context.Background(), "ana@example.com")
	require.NoError(t, err)
	assert.NotNil(t, user.EmailVerifiedAt)
	require.ErrorIs(t, s.register("ana@example.com", code), domain.ErrEmailCodeInvalid)
}

func TestRegistrationCodeTriesAndLimits(t *testing.T) {
	s := newSignUp(t)
	first, err := s.send("ana@example.com")
	require.NoError(t, err)
	for range domain.RegistrationCodeMaxAttempts {
		require.ErrorIs(t, s.register("ana@example.com", s.wrong(first)), domain.ErrEmailCodeInvalid)
	}
	require.ErrorIs(t, s.register("ana@example.com", first), domain.ErrEmailCodeInvalid)

	_, err = s.send("ana@example.com")
	require.ErrorIs(t, err, domain.ErrCodeRecentlySent)
	latest := first
	for range domain.RegistrationCodeMaxSends - 1 {
		s.now = s.now.Add(domain.RegistrationCodeWait)
		latest, err = s.send("ana@example.com")
		require.NoError(t, err)
	}
	s.now = s.now.Add(domain.RegistrationCodeWait)
	_, err = s.send("ana@example.com")
	require.ErrorIs(t, err, domain.ErrTooManyAttempts)
	var retry *auth.RetryError
	require.ErrorAs(t, err, &retry)
	assert.Equal(t, domain.RegistrationCodeWindow-5*domain.RegistrationCodeWait, retry.RetryAfter)

	require.ErrorIs(t, s.register("ana@example.com", first), domain.ErrEmailCodeInvalid)
	require.NoError(t, s.register("ana@example.com", latest))

	expired, err := s.send("bia@example.com")
	require.NoError(t, err)
	s.now = s.now.Add(domain.RegistrationCodeTTL)
	require.ErrorIs(t, s.register("bia@example.com", expired), domain.ErrEmailCodeInvalid)
}

func TestRegistrationCodeDoesNotTellThatAnEmailHasAnAccount(t *testing.T) {
	s := newSignUp(t)
	require.NoError(t, s.users.Create(context.Background(), &domain.User{ID: uuid.New(), Email: "lia@example.com"}))
	_, err := s.send("lia@example.com")
	require.NoError(t, err)
	mail := s.mailer.sent[0]
	assert.Equal(t, domain.EmailTemplateAccountExists, mail.Template)
	assert.NotContains(t, mail.Data, "Code")
	_, err = s.send("lia@example.com")
	require.ErrorIs(t, err, domain.ErrCodeRecentlySent)
	require.ErrorIs(t, s.register("lia@example.com", "7F3K-9QXM"), domain.ErrEmailCodeInvalid)
	require.ErrorIs(t, s.register("lia@example.com", ""), domain.ErrEmailCodeRequired)
}

func TestRegistrationCodeThatWasNotSentCostsNothing(t *testing.T) {
	s := newSignUp(t)
	s.mailer.fail = errors.New("connection refused")
	for range domain.RegistrationCodeMaxSends + 1 {
		_, err := s.send("ana@example.com")
		require.ErrorIs(t, err, domain.ErrEmailNotSent)
	}
	s.mailer.fail = nil
	code, err := s.send("ana@example.com")
	require.NoError(t, err)
	require.NoError(t, s.register("ana@example.com", code))
}
