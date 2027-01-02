package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/devops"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/txhook"
)

type Service struct {
	users            UserRepository
	tx               Transactor
	devices          DeviceRepository
	refreshTokens    RefreshTokenRepository
	authCodes        AuthCodeRepository
	pageSessions     PageSessions
	hasher           PasswordHasher
	tokens           TokenGenerator
	devops           devops.Notifier
	refreshExpiry    time.Duration
	registrationMode string
	preloginSecret   []byte
	registration     RegistrationCodes
	throttle         *LoginThrottle
	maxDevices       int
	deviceLimit      func(ctx context.Context, userID uuid.UUID) (int, error)
	revoker          TokenRevoker
}

type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Deps struct {
	Users            UserRepository
	Tx               Transactor
	Devices          DeviceRepository
	RefreshTokens    RefreshTokenRepository
	AuthCodes        AuthCodeRepository
	PageSessions     PageSessions
	Hasher           PasswordHasher
	Tokens           TokenGenerator
	RefreshExpiry    time.Duration
	RegistrationMode string
	PreloginSecret   []byte
	Registration     RegistrationCodes
	DevOps           devops.Notifier
	Throttle         *LoginThrottle
	MaxDevices       int
	DeviceLimit      func(ctx context.Context, userID uuid.UUID) (int, error)
	Revoker          TokenRevoker
}

func NewService(d Deps) *Service {
	mode := d.RegistrationMode
	if mode == "" {
		mode = "open"
	}
	return &Service{
		users:            d.Users,
		tx:               d.Tx,
		devices:          d.Devices,
		refreshTokens:    d.RefreshTokens,
		authCodes:        d.AuthCodes,
		pageSessions:     d.PageSessions,
		hasher:           d.Hasher,
		tokens:           d.Tokens,
		refreshExpiry:    d.RefreshExpiry,
		registrationMode: mode,
		preloginSecret:   d.PreloginSecret,
		registration:     d.Registration,
		devops:           d.DevOps,
		throttle:         d.Throttle,
		maxDevices:       d.MaxDevices,
		deviceLimit:      d.DeviceLimit,
		revoker:          d.Revoker,
	}
}

type RegisterInput struct {
	Email                     string
	Password                  string
	DisplayName               string
	Locale                    string
	Code                      string
	KDFSalt                   []byte
	PublicKey                 []byte
	EncryptedPrivateKey       []byte
	RecoveryWrappedPrivateKey []byte
}

func (in RegisterInput) keyMaterial() (int, error) {
	hasKeys := len(in.PublicKey) > 0 || len(in.EncryptedPrivateKey) > 0 || len(in.RecoveryWrappedPrivateKey) > 0
	if len(in.KDFSalt) == 0 {
		if hasKeys {
			return 0, domain.ErrInvalidInput
		}
		return domain.KDFVersionLegacy, nil
	}
	if len(in.KDFSalt) != domain.KDFSaltSize {
		return 0, domain.ErrInvalidInput
	}
	if !hasKeys {
		return domain.KDFVersionArgon2, nil
	}
	if len(in.PublicKey) != domain.X25519KeySize ||
		!domain.ValidWrappedKey(in.EncryptedPrivateKey) ||
		(len(in.RecoveryWrappedPrivateKey) > 0 && !domain.ValidWrappedKey(in.RecoveryWrappedPrivateKey)) {
		return 0, domain.ErrInvalidInput
	}
	return domain.KDFVersionArgon2, nil
}

type RegisterOutput struct {
	User *domain.User
}

func (s *Service) checkRegistrationOpen(ctx context.Context) error {
	if s.registrationMode == "closed" {
		return domain.ErrRegistrationClosed
	}
	return s.checkFirstUserMode(ctx)
}

func (s *Service) checkFirstUserMode(ctx context.Context) error {
	if s.registrationMode != "first-user" {
		return nil
	}
	userCount, err := s.users.Count(ctx)
	if err != nil {
		return err
	}
	if userCount > 0 {
		return domain.ErrRegistrationClosed
	}
	return nil
}

func (s *Service) createUser(ctx context.Context, user *domain.User, codeHash string) error {
	if s.tx == nil {
		return s.users.Create(ctx, user)
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.users.LockRegistrations(ctx); err != nil {
			return err
		}
		if err := s.checkFirstUserMode(ctx); err != nil {
			return err
		}
		if s.registration.Required {
			if err := s.registration.Codes.Spend(ctx, s.registration.emailHash(user.Email), codeHash); err != nil {
				return err
			}
		}
		return s.users.Create(ctx, user)
	})
}

func (s *Service) Register(ctx context.Context, input RegisterInput) (*RegisterOutput, error) {
	input.Email = domain.NormalizeEmail(input.Email)
	if !domain.ValidEmail(input.Email) || input.Password == "" {
		return nil, domain.ErrInvalidInput
	}

	if len(input.Password) < domain.MinPasswordLength {
		return nil, domain.ErrInvalidInput
	}
	kdfVersion, err := input.keyMaterial()
	if err != nil {
		return nil, err
	}

	if err := s.checkRegistrationOpen(ctx); err != nil {
		return nil, err
	}
	var codeHash string
	if s.registration.Required {
		if codeHash, err = s.checkRegistrationCode(ctx, input.Email, input.Code); err != nil {
			return nil, err
		}
	}

	_, err = s.users.GetByEmail(ctx, input.Email)
	if err == nil {
		return nil, domain.ErrAlreadyExists
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	hash, err := s.hasher.HashFor(kdfVersion, input.Password)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	user := &domain.User{
		ID:           uuid.New(),
		Email:        input.Email,
		PasswordHash: hash,
		DisplayName:  input.DisplayName,
		Locale:       domain.SupportedLocale(input.Locale),
		KDFVersion:   kdfVersion,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if kdfVersion == domain.KDFVersionArgon2 {
		user.KDFSalt = input.KDFSalt
		user.PublicKey = input.PublicKey
		user.EncryptedPrivateKey = input.EncryptedPrivateKey
		user.RecoveryWrappedPrivateKey = input.RecoveryWrappedPrivateKey
	}
	if s.registration.Required {
		user.EmailVerifiedAt = &now
	}

	if err := s.createUser(ctx, user, codeHash); err != nil {
		return nil, err
	}

	s.notifyDevOps(ctx, devops.Event{
		Type:        "account.created",
		UserID:      user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		OccurredAt:  now,
		Fields: map[string]string{
			"registration_mode": s.registrationMode,
		},
	})

	return &RegisterOutput{User: user}, nil
}

type PreloginOutput struct {
	KDFVersion int
	KDFSalt    []byte
}

func (s *Service) Prelogin(ctx context.Context, email string) (*PreloginOutput, error) {
	email = domain.NormalizeEmail(email)
	if email == "" {
		return nil, domain.ErrInvalidInput
	}
	user, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return &PreloginOutput{KDFVersion: domain.KDFVersionArgon2, KDFSalt: FakePreloginSalt(s.preloginSecret, email)}, nil
		}
		return nil, err
	}
	if user.KDFVersion != domain.KDFVersionArgon2 {
		return &PreloginOutput{KDFVersion: domain.KDFVersionLegacy}, nil
	}
	return &PreloginOutput{KDFVersion: domain.KDFVersionArgon2, KDFSalt: user.KDFSalt}, nil
}

func FakePreloginSalt(secret []byte, email string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("prelogin:" + strings.ToLower(strings.TrimSpace(email))))
	return mac.Sum(nil)[:domain.KDFSaltSize]
}

type LoginInput struct {
	Email      string
	Password   string
	ClientIP   string
	DeviceID   uuid.UUID
	DeviceName string
	DeviceType string
}

type DeviceInput struct {
	ID   uuid.UUID
	Name string
	Type string
}

type LoginOutput struct {
	AccessToken  string
	RefreshToken string
	User         *domain.User
}

func (s *Service) Login(ctx context.Context, input LoginInput) (*LoginOutput, error) {
	user, err := s.VerifyCredentials(ctx, input.Email, input.Password, input.ClientIP)
	if err != nil {
		return nil, err
	}
	return s.openSession(ctx, user, DeviceInput{ID: input.DeviceID, Name: input.DeviceName, Type: input.DeviceType})
}

func (s *Service) VerifyCredentials(ctx context.Context, email, password, clientIP string) (*domain.User, error) {
	email = domain.NormalizeEmail(email)
	if email == "" || password == "" {
		return nil, domain.ErrInvalidInput
	}

	attemptKey := throttleKey(email, clientIP)
	if retry := s.throttle.Blocked(attemptKey); retry > 0 {
		return nil, &RetryError{Err: domain.ErrTooManyAttempts, RetryAfter: retry}
	}

	user, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			_ = s.hasher.Compare(s.hasher.DummyHash(), password)
			s.throttle.Fail(attemptKey)
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}

	if err := s.hasher.Compare(user.PasswordHash, password); err != nil {
		if errors.Is(err, domain.ErrServerBusy) {
			return nil, err
		}
		s.throttle.Fail(attemptKey)
		return nil, domain.ErrInvalidCredentials
	}
	s.throttle.Succeed(attemptKey)
	s.upgradePasswordHash(ctx, user, password)
	return user, nil
}

func (s *Service) openSession(ctx context.Context, user *domain.User, input DeviceInput) (*LoginOutput, error) {
	device, err := s.devices.GetByID(ctx, input.ID)
	revokedDeviceReactivated := false
	if err == nil && device.IsAgent {
		return nil, domain.ErrDeviceConflict
	}
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}

		deviceToken, err := s.tokens.GenerateRefreshToken()
		if err != nil {
			return nil, err
		}

		device = &domain.Device{
			ID:          input.ID,
			UserID:      user.ID,
			DeviceName:  input.Name,
			DeviceType:  input.Type,
			DeviceToken: s.tokens.HashToken(deviceToken),
			LastSeenAt:  time.Now(),
			CreatedAt:   time.Now(),
		}

		if err := s.checkDeviceLimit(ctx, user.ID); err != nil {
			return nil, err
		}
		if err := s.devices.Create(ctx, device); err != nil {
			return nil, err
		}
	} else {
		if device.UserID != user.ID {
			s.notifyDevOps(ctx, devops.Event{
				Type:        "auth.device_conflict",
				UserID:      user.ID,
				Email:       user.Email,
				DisplayName: user.DisplayName,
				OccurredAt:  time.Now(),
				Fields: map[string]string{
					"device_id":     device.ID.String(),
					"owner_user_id": device.UserID.String(),
				},
			})
			return nil, domain.ErrDeviceConflict
		}
		if device.Revoked {
			revokedDeviceReactivated = true
			device.Revoked = false
		}
		device.DeviceName = input.Name
		device.DeviceType = input.Type
		device.LastSeenAt = time.Now()
		if err := s.devices.Update(ctx, device); err != nil {
			return nil, err
		}
	}

	accessToken, err := s.tokens.GenerateAccessToken(user.ID, user.Email, device.ID)
	if err != nil {
		return nil, err
	}

	refreshToken, err := s.tokens.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	familyID := uuid.New()
	rt := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    user.ID,
		DeviceID:  device.ID,
		TokenHash: s.tokens.HashToken(refreshToken),
		FamilyID:  familyID,
		ExpiresAt: time.Now().Add(s.refreshExpiry),
		CreatedAt: time.Now(),
	}

	if err := s.refreshTokens.Create(ctx, rt); err != nil {
		return nil, err
	}

	if revokedDeviceReactivated {
		event := devops.Event{
			Type:        "auth.revoked_device_reactivated",
			UserID:      user.ID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			OccurredAt:  time.Now(),
			Fields: map[string]string{
				"device_id":   device.ID.String(),
				"device_name": device.DeviceName,
				"device_type": device.DeviceType,
			},
		}
		txhook.AfterCommit(ctx, func() { s.notifyDevOps(ctx, event) })
	}

	return &LoginOutput{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User:         user,
	}, nil
}

type RefreshInput struct {
	RefreshToken string
}

type RefreshOutput struct {
	AccessToken  string
	RefreshToken string
}

func (s *Service) Refresh(ctx context.Context, input RefreshInput) (*RefreshOutput, error) {
	if input.RefreshToken == "" {
		return nil, domain.ErrInvalidInput
	}

	tokenHash := s.tokens.HashToken(input.RefreshToken)
	stored, err := s.refreshTokens.GetByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrInvalidCredentials
		}
		return nil, err
	}

	user, err := s.users.GetByID(ctx, stored.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrAccountDeleted
	}
	if err != nil {
		return nil, err
	}

	device, err := s.devices.GetByID(ctx, stored.DeviceID)
	if err != nil {
		return nil, err
	}
	if device.Revoked || device.UserID != stored.UserID {
		_ = s.refreshTokens.RevokeByFamilyID(ctx, stored.FamilyID)
		return nil, domain.ErrDeviceRevoked
	}

	rotated := stored.Revoked && stored.RotatedAt != nil
	if stored.Revoked && !rotated {
		_ = s.refreshTokens.RevokeByFamilyID(ctx, stored.FamilyID)
		return nil, domain.ErrTokenReuseDetected
	}

	if time.Now().After(stored.ExpiresAt) {
		return nil, domain.ErrTokenExpired
	}

	accessToken, err := s.tokens.GenerateAccessToken(user.ID, user.Email, stored.DeviceID)
	if err != nil {
		return nil, err
	}

	newRefreshToken, err := s.tokens.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	newRT := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    stored.UserID,
		DeviceID:  stored.DeviceID,
		TokenHash: s.tokens.HashToken(newRefreshToken),
		FamilyID:  stored.FamilyID,
		ExpiresAt: time.Now().Add(s.refreshExpiry),
		CreatedAt: time.Now(),
	}

	reused := false
	if err := s.runInTx(ctx, func(ctx context.Context) error {
		accepted, err := s.spendRefreshToken(ctx, stored)
		if err != nil {
			return err
		}
		if !accepted {
			reused = true
			return domain.ErrTokenReuseDetected
		}
		return s.refreshTokens.Create(ctx, newRT)
	}); err != nil {
		if reused {
			_ = s.refreshTokens.RevokeByFamilyID(ctx, stored.FamilyID)
		}
		return nil, err
	}
	_ = s.devices.UpdateLastSeen(ctx, device.ID)

	return &RefreshOutput{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
	}, nil
}

func (s *Service) spendRefreshToken(ctx context.Context, token *domain.RefreshToken) (bool, error) {
	if !token.Revoked {
		return s.refreshTokens.RevokeIfActive(ctx, token.ID)
	}
	if time.Since(*token.RotatedAt) <= refreshReuseGrace {
		return s.refreshTokens.FamilyIsActive(ctx, token.FamilyID)
	}
	return s.refreshTokens.RevokeUnusedSuccessors(ctx, token)
}

type LogoutInput struct {
	UserID     uuid.UUID
	DeviceID   uuid.UUID
	AllDevices bool
}

func (s *Service) Logout(ctx context.Context, input LogoutInput) error {
	if input.AllDevices {
		if err := s.refreshTokens.RevokeAllByUserID(ctx, input.UserID); err != nil {
			return err
		}
		if s.pageSessions != nil {
			if err := s.pageSessions.DeleteByUser(ctx, input.UserID); err != nil {
				return err
			}
		}
		if s.revoker != nil {
			s.revoker.RevokeUser(ctx, input.UserID)
		}
		return nil
	}
	if err := s.refreshTokens.RevokeAllByDeviceID(ctx, input.DeviceID); err != nil {
		return err
	}
	if s.pageSessions != nil {
		if err := s.pageSessions.DeleteByDevice(ctx, input.UserID, input.DeviceID); err != nil {
			return err
		}
	}
	if s.revoker != nil {
		s.revoker.RevokeDevice(ctx, input.DeviceID)
	}
	return nil
}

func (s *Service) notifyDevOps(ctx context.Context, event devops.Event) {
	if s.devops == nil {
		return
	}
	_ = s.devops.Notify(ctx, event)
}

func (s *Service) upgradePasswordHash(ctx context.Context, user *domain.User, password string) {
	if !s.hasher.NeedsRehash(user.PasswordHash, user.KDFVersion) {
		return
	}
	hash, err := s.hasher.HashFor(user.KDFVersion, password)
	if err != nil {
		return
	}
	upgraded, err := s.users.Edit(ctx, user.ID, func(stored *domain.User) error {
		if stored.PasswordHash != user.PasswordHash {
			return domain.ErrInvalidCredentials
		}
		stored.PasswordHash = hash
		return nil
	})
	if err != nil {
		log.Warn().Err(err).Str("user_id", user.ID.String()).Msg("auth: password hash upgrade failed")
		return
	}
	*user = *upgraded
}

func (s *Service) checkDeviceLimit(ctx context.Context, userID uuid.UUID) error {
	limit := s.maxDevices
	if s.deviceLimit != nil {
		var err error
		limit, err = s.deviceLimit(ctx, userID)
		if err != nil {
			return err
		}
	}
	if limit <= 0 {
		return nil
	}
	devices, err := s.devices.ListByUserID(ctx, userID)
	if err != nil {
		return err
	}
	active := 0
	for i := range devices {
		if !devices[i].Revoked {
			active++
		}
	}
	if active >= limit {
		return domain.ErrLimitReached
	}
	return nil
}

const refreshReuseGrace = 30 * time.Second

func (s *Service) runInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if s.tx == nil {
		return fn(ctx)
	}
	return s.tx.RunInTx(ctx, fn)
}
