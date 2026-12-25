package user

import (
	"context"
	"errors"
	"log/slog"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
)

type UserTrustedDeviceService interface {
	ListDevices(ctx context.Context, userID int64) ([]UserTrustedDevice, error)
	// DeleteDevice removes one of the caller's own devices (device.delete).
	DeleteDevice(ctx context.Context, deviceUUID string) error
	// RevokeUserDevice is an admin's revocation of a user's device
	// (device.admin_revoke).
	RevokeUserDevice(ctx context.Context, deviceUUID string) error
}

type userTrustedDeviceService struct {
	repo  UserTrustedDeviceRepository
	audit *auditlog.Recorder
}

// NewUserTrustedDeviceService builds the trusted-device service. The audit
// recorder is required (ARC-002).
func NewUserTrustedDeviceService(repo UserTrustedDeviceRepository, audit *auditlog.Recorder) (UserTrustedDeviceService, error) {
	if audit == nil {
		return nil, errors.New("user: trusted device service needs an audit recorder")
	}
	return &userTrustedDeviceService{repo: repo, audit: audit}, nil
}

// ListDevices returns only devices that are still inside their trust window.
//
// It used to call FindByUserID, which has no expiry predicate, so the "devices
// that skip MFA" screen listed devices that no longer skip MFA — the page said
// the opposite of the truth about the user's own security posture, and revoking
// an already-expired entry was the only action it offered.
func (s *userTrustedDeviceService) ListDevices(ctx context.Context, userID int64) ([]UserTrustedDevice, error) {
	return s.repo.FindActiveByUserID(ctx, userID)
}

func (s *userTrustedDeviceService) DeleteDevice(ctx context.Context, deviceUUID string) error {
	return s.deleteDevice(ctx, "device.delete", deviceUUID)
}

func (s *userTrustedDeviceService) RevokeUserDevice(ctx context.Context, deviceUUID string) error {
	return s.deleteDevice(ctx, "device.admin_revoke", deviceUUID)
}

func (s *userTrustedDeviceService) deleteDevice(ctx context.Context, action, deviceUUID string) error {
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.repo.DeleteByUUID(ctx, deviceUUID); err != nil {
			return err
		}
		s.audit.Record(ctx, auditlog.Event{
			TenantID: requestTenantID(ctx), Action: action, ResourceType: "trusted_device", ResourceID: deviceUUID,
			Change: auditlog.Change{Before: map[string]string{"device_id": deviceUUID}},
		})
		return nil
	})
	if err != nil {
		slog.ErrorContext(ctx, "failed to delete trusted device", "uuid", logging.Sanitize(deviceUUID), "error", logging.Sanitize(err.Error()))
		return err
	}
	return nil
}
