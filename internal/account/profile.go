package account

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return s.users.GetByID(ctx, userID)
}

func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, input UpdateProfileInput) (*domain.User, error) {
	return s.users.Edit(ctx, userID, func(user *domain.User) error {
		if input.DisplayName != nil {
			name := strings.TrimSpace(*input.DisplayName)
			if name == "" || utf8.RuneCountInString(name) > maxDisplayNameRunes {
				return domain.ErrInvalidInput
			}
			user.DisplayName = name
		}
		if input.Locale != nil {
			user.Locale = domain.SupportedLocale(*input.Locale)
		}
		return nil
	})
}
