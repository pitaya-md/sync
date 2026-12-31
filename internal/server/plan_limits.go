package server

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/subscription"
)

func planStorageLimit(plans *subscription.PlanBook) func(context.Context, uuid.UUID) (int64, error) {
	if plans == nil {
		return nil
	}
	return func(ctx context.Context, ownerID uuid.UUID) (int64, error) {
		_, limits, err := plans.Resolve(ctx, ownerID)
		if err != nil {
			return 0, err
		}
		return limits.StorageBytes, nil
	}
}

func planVaultLimit(plans *subscription.PlanBook, tenancy int) func(context.Context, uuid.UUID) (int, error) {
	if plans == nil {
		return nil
	}
	return func(ctx context.Context, userID uuid.UUID) (int, error) {
		_, limits, err := plans.Resolve(ctx, userID)
		if err != nil {
			return 0, err
		}
		return subscription.CapLimit(limits.Vaults, tenancy), nil
	}
}

func planDeviceLimit(plans *subscription.PlanBook, tenancy int) func(context.Context, uuid.UUID) (int, error) {
	if plans == nil {
		return nil
	}
	return func(ctx context.Context, userID uuid.UUID) (int, error) {
		_, limits, err := plans.Resolve(ctx, userID)
		if err != nil {
			return 0, err
		}
		return subscription.CapLimit(limits.Devices, tenancy), nil
	}
}

type usageReader struct {
	plans         *subscription.PlanBook
	vaults        VaultRepository
	teams         TeamRepository
	devices       DeviceRepository
	vaultTenancy  int
	deviceTenancy int
}

func newUsageReader(plans *subscription.PlanBook, vaults VaultRepository, teams TeamRepository, devices DeviceRepository, vaultTenancy, deviceTenancy int) subscription.UsageReader {
	if plans == nil {
		return nil
	}
	return &usageReader{plans: plans, vaults: vaults, teams: teams, devices: devices, vaultTenancy: vaultTenancy, deviceTenancy: deviceTenancy}
}

func (u *usageReader) Usage(ctx context.Context, userID uuid.UUID) (subscription.UsageResponse, error) {
	plan, limits, err := u.plans.Resolve(ctx, userID)
	if err != nil {
		return subscription.UsageResponse{}, err
	}
	summaries, err := u.vaults.ListSummariesForUser(ctx, userID)
	if err != nil {
		return subscription.UsageResponse{}, err
	}
	var used int64
	owned := 0
	for i := range summaries {
		if summaries[i].Role != domain.VaultRoleOwner {
			continue
		}
		owned++
		used += summaries[i].StorageUsedBytes
	}
	if u.teams != nil {
		images, err := u.teams.SumOwnedImageBytes(ctx, userID)
		if err != nil {
			return subscription.UsageResponse{}, err
		}
		used += images
	}
	devices, err := u.devices.ListByUserID(ctx, userID)
	if err != nil {
		return subscription.UsageResponse{}, err
	}
	active := 0
	for i := range devices {
		if !devices[i].Revoked {
			active++
		}
	}
	return subscription.UsageResponse{
		Plan:              plan,
		StorageUsedBytes:  used,
		StorageLimitBytes: limits.StorageBytes,
		VaultsOwned:       owned,
		VaultsLimit:       subscription.CapLimit(limits.Vaults, u.vaultTenancy),
		Devices:           active,
		DevicesLimit:      subscription.CapLimit(limits.Devices, u.deviceTenancy),
	}, nil
}
