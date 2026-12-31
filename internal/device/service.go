package device

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type Service struct {
	revoker       TokenRevoker
	devices       DeviceRepository
	refreshTokens RefreshTokenRepository
	pageSessions  PageSessions
}

type Deps struct {
	Devices       DeviceRepository
	RefreshTokens RefreshTokenRepository
	PageSessions  PageSessions
	Revoker       TokenRevoker
}

func NewService(d Deps) *Service {
	return &Service{
		devices:       d.Devices,
		refreshTokens: d.RefreshTokens,
		pageSessions:  d.PageSessions,
		revoker:       d.Revoker,
	}
}

type DeviceInfo struct {
	ID         uuid.UUID
	DeviceName string
	DeviceType string
	LastSeenAt string
	CreatedAt  string
	Revoked    bool
	IsCurrent  bool
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, currentDeviceID uuid.UUID) ([]DeviceInfo, error) {
	devices, err := s.devices.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	result := make([]DeviceInfo, 0, len(devices))
	for _, d := range devices {
		result = append(result, DeviceInfo{
			ID:         d.ID,
			DeviceName: d.DeviceName,
			DeviceType: d.DeviceType,
			LastSeenAt: d.LastSeenAt.Format("2006-01-02T15:04:05Z"),
			CreatedAt:  d.CreatedAt.Format("2006-01-02T15:04:05Z"),
			Revoked:    d.Revoked,
			IsCurrent:  d.ID == currentDeviceID,
		})
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, userID uuid.UUID, deviceID uuid.UUID) (*DeviceInfo, error) {
	device, err := s.devices.GetByID(ctx, deviceID)
	if err != nil {
		return nil, err
	}

	if device.UserID != userID || device.IsAgent {
		return nil, domain.ErrNotFound
	}

	return &DeviceInfo{
		ID:         device.ID,
		DeviceName: device.DeviceName,
		DeviceType: device.DeviceType,
		LastSeenAt: device.LastSeenAt.Format("2006-01-02T15:04:05Z"),
		CreatedAt:  device.CreatedAt.Format("2006-01-02T15:04:05Z"),
		Revoked:    device.Revoked,
	}, nil
}

type RevokeDeviceInput struct {
	UserID          uuid.UUID
	DeviceID        uuid.UUID
	CurrentDeviceID uuid.UUID
}

func (s *Service) Revoke(ctx context.Context, input RevokeDeviceInput) error {
	device, err := s.devices.GetByID(ctx, input.DeviceID)
	if err != nil {
		return err
	}

	if device.UserID != input.UserID || device.IsAgent {
		return domain.ErrNotFound
	}

	if device.ID == input.CurrentDeviceID {
		return domain.ErrInvalidInput
	}

	if device.Revoked {
		return nil
	}

	if err := s.devices.Revoke(ctx, device.ID); err != nil {
		return err
	}

	if err := s.refreshTokens.RevokeAllByDeviceID(ctx, device.ID); err != nil {
		return err
	}
	if s.pageSessions != nil {
		if err := s.pageSessions.DeleteByDevice(ctx, device.UserID, device.ID); err != nil {
			return err
		}
	}
	if s.revoker != nil {
		s.revoker.RevokeDevice(ctx, device.ID)
	}
	return nil
}

type UpdateDeviceInput struct {
	UserID     uuid.UUID
	DeviceID   uuid.UUID
	DeviceName string
}

func (s *Service) Update(ctx context.Context, input UpdateDeviceInput) (*DeviceInfo, error) {
	device, err := s.devices.GetByID(ctx, input.DeviceID)
	if err != nil {
		return nil, err
	}

	if device.UserID != input.UserID || device.IsAgent {
		return nil, domain.ErrNotFound
	}

	if input.DeviceName == "" {
		return nil, domain.ErrInvalidInput
	}

	device.DeviceName = input.DeviceName
	if err := s.devices.Update(ctx, device); err != nil {
		return nil, err
	}

	return &DeviceInfo{
		ID:         device.ID,
		DeviceName: device.DeviceName,
		DeviceType: device.DeviceType,
		LastSeenAt: device.LastSeenAt.Format("2006-01-02T15:04:05Z"),
		CreatedAt:  device.CreatedAt.Format("2006-01-02T15:04:05Z"),
		Revoked:    device.Revoked,
	}, nil
}
