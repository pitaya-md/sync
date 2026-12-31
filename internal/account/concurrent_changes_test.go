package account_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/account"
	"github.com/pitaya-md/sync/internal/auth"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/stretchr/testify/require"
)

type avatarProcessorFunc func() error

func (f avatarProcessorFunc) Process(io.Reader) ([]byte, error) {
	return []byte("jpeg"), f()
}

type hasherWithHook struct {
	account.PasswordHasher
	beforeHash func()
}

func (h *hasherWithHook) HashFor(kdfVersion int, password string) (string, error) {
	if hook := h.beforeHash; hook != nil {
		h.beforeHash = nil
		hook()
	}
	return h.PasswordHasher.HashFor(kdfVersion, password)
}

func TestChangesMadeAtTheSameTimeKeepTheNewPassword(t *testing.T) {
	ctx := context.Background()
	users := fake.NewUserRepository()
	bcrypt := auth.NewBcryptHasherWithCost(4)
	hasher := &hasherWithHook{PasswordHasher: bcrypt}
	hash, err := bcrypt.HashFor(domain.KDFVersionLegacy, "first password")
	require.NoError(t, err)
	user := &domain.User{ID: uuid.New(), Email: "lia@example.com", PasswordHash: hash, Locale: "en"}
	require.NoError(t, users.Create(ctx, user))

	var svc *account.Service
	changePassword := func(from, to string) error {
		return svc.ChangePassword(ctx, account.ChangePasswordInput{UserID: user.ID, CurrentPassword: from, NewPassword: to})
	}
	svc = account.NewService(account.Deps{
		Users:         users,
		Tokens:        fake.NewUserTokenRepository(),
		RefreshTokens: fake.NewRefreshTokenRepository(),
		Outbox:        fake.NewEmailOutboxRepository(),
		Hasher:        hasher,
		Tx:            fake.NewTransactor(),
		Blobs:         fake.NewBlobStorage(),
		Avatars:       avatarProcessorFunc(func() error { return changePassword("first password", "second password") }),
		ResetCodeKey:  []byte("0123456789abcdef0123456789abcdef"),
	})

	saved, err := svc.SetAvatar(ctx, user.ID, strings.NewReader("image"))
	require.NoError(t, err)
	require.NotEmpty(t, saved.AvatarKey)
	stored, err := users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, saved.AvatarKey, stored.AvatarKey)
	require.NoError(t, bcrypt.Compare(stored.PasswordHash, "second password"))

	hasher.beforeHash = func() { require.NoError(t, changePassword("second password", "third password")) }
	require.ErrorIs(t, changePassword("second password", "stale password"), domain.ErrInvalidCredentials)
	stored, err = users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.NoError(t, bcrypt.Compare(stored.PasswordHash, "third password"))
}

type guardFunc func(check func() error) error

func (g guardFunc) Guard(_, _ string, check func() error) error { return g(check) }

func TestRecoveryKeyNeedsThePasswordThatIsStillInUse(t *testing.T) {
	ctx := context.Background()
	users := fake.NewUserRepository()
	hasher := auth.NewBcryptHasherWithCost(4)
	user := &domain.User{
		ID: uuid.New(), Email: "lia@example.com", KDFVersion: domain.KDFVersionArgon2,
		PublicKey: make([]byte, 32), EncryptedPrivateKey: make([]byte, 60), RecoveryWrappedPrivateKey: []byte("old"),
	}
	var err error
	user.PasswordHash, err = hasher.HashFor(user.KDFVersion, "first password")
	require.NoError(t, err)
	require.NoError(t, users.Create(ctx, user))
	svc := account.NewService(account.Deps{Users: users, Hasher: hasher, Guard: guardFunc(func(check func() error) error {
		require.NoError(t, check())
		_, err := users.Edit(ctx, user.ID, func(user *domain.User) error {
			user.PasswordHash = "changed meanwhile"
			return nil
		})
		return err
	})})

	_, err = svc.ReplaceRecoveryKey(ctx, account.ReplaceRecoveryKeyInput{UserID: user.ID, CurrentPassword: "first password", Wrapped: make([]byte, 60)})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	stored, err := users.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, []byte("old"), stored.RecoveryWrappedPrivateKey)
}
