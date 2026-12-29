package user

import (
	"context"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/picture"
)

// MaxProfilePictureBytes caps an uploaded avatar, as chk_profile_pictures_size
// does for writers that never touch this service.
const MaxProfilePictureBytes = picture.MaxBytes

// ValidateProfileURL bounds an externally hosted avatar URL.
//
// https only and no embedded credentials: the value is rendered as an <img> src
// for anyone who views the profile, so http is mixed content and a user:pass@
// link leaks a credential into markup and referrer headers. Rejecting
// non-http(s) schemes also keeps javascript: and data: out of that attribute.
func ValidateProfileURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len(value) > 2048 {
		return "", apperror.NewValidation("the image URL is too long")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return "", apperror.NewValidation("the image URL is not a valid absolute URL")
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return "", apperror.NewValidation("the image URL must use https")
	}
	if parsed.User != nil {
		return "", apperror.NewValidation("the image URL must not contain credentials")
	}
	return value, nil
}

// SetProfilePicture stores an uploaded avatar and points the profile's URL at
// it.
//
// profile_url is the durable contract — a profile always simply has a URL — so
// an upload sets it to this service's serve path. When object storage arrives,
// this method writes there and sets the returned URL instead; the profile
// model, the API response and every client are untouched.
func (s *profileService) SetProfilePicture(ctx context.Context, profileUUID uuid.UUID, userID int64, image *ProfilePicture) (string, error) {
	profile, err := s.requireOwnedProfile(ctx, profileUUID, userID)
	if err != nil {
		return "", err
	}
	if s.profilePictureRepo == nil {
		return "", apperror.NewInternal("profile picture storage is not configured", nil)
	}

	servePath := ProfilePictureURL(profileUUID)
	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		if err := s.profilePictureRepo.Upsert(txCtx, &ProfilePictureRecord{
			ProfileID:   profile.ProfileID,
			Data:        image.Data,
			ContentType: image.ContentType,
			ETag:        image.ETag,
		}); err != nil {
			return err
		}
		// Same transaction: a stored image the profile does not point at is
		// invisible, and a URL with no image behind it is a broken avatar.
		return tx.Model(&Profile{}).
			Where("profile_id = ?", profile.ProfileID).
			Update("profile_url", servePath).Error
	})
	if err != nil {
		return "", apperror.NewInternal("could not save the profile picture", err)
	}
	return servePath, nil
}

// ClearProfilePicture removes an uploaded avatar and the URL pointing at it.
func (s *profileService) ClearProfilePicture(ctx context.Context, profileUUID uuid.UUID, userID int64) error {
	profile, err := s.requireOwnedProfile(ctx, profileUUID, userID)
	if err != nil {
		return err
	}
	if s.profilePictureRepo == nil {
		return apperror.NewInternal("profile picture storage is not configured", nil)
	}

	err = database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)
		if err := s.profilePictureRepo.Delete(txCtx, profile.ProfileID); err != nil {
			return err
		}
		// Only clear the URL if it pointed at the image just deleted. A user who
		// set an external link after uploading should keep that link.
		return tx.Model(&Profile{}).
			Where("profile_id = ? AND profile_url = ?", profile.ProfileID, ProfilePictureURL(profileUUID)).
			Update("profile_url", nil).Error
	})
	if err != nil {
		return apperror.NewInternal("could not remove the profile picture", err)
	}
	return nil
}

// EnsureProfileOwnedBy reports an error unless the profile belongs to userID.
//
// Separate from requireOwnedProfile so the read path can ask the question
// without loading a picture it may not be allowed to see.
func (s *profileService) EnsureProfileOwnedBy(ctx context.Context, profileUUID uuid.UUID, userID int64) error {
	_, err := s.requireOwnedProfile(ctx, profileUUID, userID)
	return err
}

// EnsureProfileInTenant reports not-found unless the profile's user belongs to
// tenantID. user:read is a tenant-scoped grant; without this a tenant admin
// could fetch any tenant's avatars by profile UUID (TEN-018).
func (s *profileService) EnsureProfileInTenant(ctx context.Context, profileUUID uuid.UUID, tenantID int64) error {
	profile, err := s.profileRepo.FindByUUID(ctx, profileUUID)
	if err != nil {
		return apperror.NewInternal("could not load the profile", err)
	}
	if profile == nil {
		return apperror.NewNotFound("profile")
	}
	owner, err := s.userRepo.FindByID(ctx, profile.UserID)
	if err != nil {
		return apperror.NewInternal("could not load the profile's user", err)
	}
	if owner == nil || owner.TenantID != tenantID {
		return apperror.NewNotFound("profile")
	}
	return nil
}

// GetProfilePicture returns the stored avatar for serving.
func (s *profileService) GetProfilePicture(ctx context.Context, profileUUID uuid.UUID) (*ProfilePicture, error) {
	record, err := s.loadPictureRecord(ctx, profileUUID, false)
	if err != nil {
		return nil, err
	}
	return &ProfilePicture{Data: record.Data, ContentType: record.ContentType, ETag: record.ETag}, nil
}

// GetProfilePictureETag returns the validator WITHOUT reading the image, so a
// conditional request costs a small row read instead of up to 2 MiB.
func (s *profileService) GetProfilePictureETag(ctx context.Context, profileUUID uuid.UUID) (string, error) {
	record, err := s.loadPictureRecord(ctx, profileUUID, true)
	if err != nil {
		return "", err
	}
	return record.ETag, nil
}

func (s *profileService) loadPictureRecord(ctx context.Context, profileUUID uuid.UUID, metaOnly bool) (*ProfilePictureRecord, error) {
	if s.profilePictureRepo == nil {
		return nil, apperror.NewNotFound("profile picture")
	}
	profile, err := s.profileRepo.FindByUUID(ctx, profileUUID)
	if err != nil {
		return nil, apperror.NewInternal("could not load the profile", err)
	}
	if profile == nil {
		return nil, apperror.NewNotFound("profile")
	}

	var record *ProfilePictureRecord
	if metaOnly {
		record, err = s.profilePictureRepo.FindMetaByProfileID(ctx, profile.ProfileID)
	} else {
		record, err = s.profilePictureRepo.FindByProfileID(ctx, profile.ProfileID)
	}
	if err != nil {
		return nil, apperror.NewInternal("could not load the profile picture", err)
	}
	if record == nil {
		return nil, apperror.NewNotFound("profile picture")
	}
	return record, nil
}

// requireOwnedProfile loads a profile and refuses one belonging to somebody
// else, so a UUID alone is not authority to change another user's picture.
func (s *profileService) requireOwnedProfile(ctx context.Context, profileUUID uuid.UUID, userID int64) (*Profile, error) {
	profile, err := s.profileRepo.FindByUUID(ctx, profileUUID)
	if err != nil {
		return nil, apperror.NewInternal("could not load the profile", err)
	}
	if profile == nil {
		return nil, apperror.NewNotFound("profile")
	}
	if profile.UserID != userID {
		// Not-found rather than forbidden: a caller probing UUIDs learns nothing
		// about which ones exist.
		return nil, apperror.NewNotFound("profile")
	}
	return profile, nil
}

// ProfilePictureURL is the path an uploaded avatar is served from. Kept in one
// place so the stored profile_url, the router and the API response cannot
// disagree.
func ProfilePictureURL(profileUUID uuid.UUID) string {
	return "/api/v1/profiles/" + profileUUID.String() + "/picture"
}
