package branding

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/picture"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// unusedImageAge is how long an uploaded picture may wait for the theme or the
// application it was uploaded for to be saved.
const unusedImageAge = 24 * time.Hour

// BrandImageService keeps the pictures of themes and applications.
type BrandImageService interface {
	// Upload stores a decoded picture and returns the address to save.
	Upload(ctx context.Context, tenantID int64, image *picture.Picture) (string, error)
	Get(ctx context.Context, id uuid.UUID) (*picture.Picture, error)
}

type brandImageService struct {
	images BrandImageRepository
	audit  *auditlog.Recorder
	now    func() time.Time
}

// NewBrandImageService creates a BrandImageService. The audit recorder is
// required: who uploaded a picture that everyone can see is on record.
func NewBrandImageService(images BrandImageRepository, audit *auditlog.Recorder) (BrandImageService, error) {
	if audit == nil {
		return nil, apperror.NewInternal("brand image service needs an audit recorder", nil)
	}
	return &brandImageService{images: images, audit: audit, now: time.Now}, nil
}

func (s *brandImageService) Upload(ctx context.Context, tenantID int64, image *picture.Picture) (string, error) {
	row := &BrandImage{
		BrandImageUUID: uuid.Must(uuid.NewV7()),
		TenantID:       tenantID,
		Data:           image.Data,
		ContentType:    image.ContentType,
		ETag:           image.ETag,
	}
	url := shared.BrandImagePathPrefix + "images/" + row.BrandImageUUID.String()
	err := s.audit.InTx(ctx, func(ctx context.Context) error {
		// The upload is the moment the table grows, so it is also when it is tidied.
		if err := s.images.DeleteUnused(ctx, tenantID, s.now().Add(-unusedImageAge)); err != nil {
			return err
		}
		if err := s.images.Create(ctx, row); err != nil {
			return err
		}
		s.audit.Record(ctx, auditlog.Event{
			TenantID:     tenantID,
			Action:       "upload_image",
			ResourceType: "branding",
			ResourceID:   row.BrandImageUUID.String(),
			Change:       auditlog.Change{After: map[string]any{"url": url, "content_type": row.ContentType, "size": len(row.Data)}},
		})
		return nil
	})
	if err != nil {
		return "", apperror.NewInternal("could not save the picture", err)
	}
	return url, nil
}

func (s *brandImageService) Get(ctx context.Context, id uuid.UUID) (*picture.Picture, error) {
	row, err := s.images.FindByUUID(ctx, id)
	if err != nil {
		return nil, apperror.NewInternal("could not load the picture", err)
	}
	if row == nil {
		return nil, apperror.NewNotFound("picture")
	}
	return &picture.Picture{Data: row.Data, ContentType: row.ContentType, ETag: row.ETag}, nil
}
