package shared

import (
	"regexp"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-ozzo/ozzo-validation/v4/is"
)

// BrandImagePathPrefix starts the address of a picture that was uploaded here.
// It is stored without a host, so it stays right when the host changes.
const BrandImagePathPrefix = "/public/branding/"

var uploadedImagePath = regexp.MustCompile(`^/public/branding/(images/[0-9a-f-]{36}|[0-9a-f-]{36}/logo)$`)

// IsUploadedImage reports whether raw is the address of an uploaded picture.
func IsUploadedImage(raw string) bool { return uploadedImagePath.MatchString(raw) }

// ValidateImageURL accepts an uploaded picture or an http(s) address of one.
func ValidateImageURL(field string) validation.Rule {
	return validation.By(func(value any) error {
		raw, _ := value.(string)
		if raw == "" || IsUploadedImage(raw) {
			return nil
		}
		if len(raw) > 2048 {
			return validation.NewError("validation_url", field+" must not exceed 2048 characters")
		}
		if is.URL.Validate(raw) != nil || !httpAddress.MatchString(raw) {
			return validation.NewError("validation_url", field+" must be a valid URL")
		}
		return nil
	})
}

var httpAddress = regexp.MustCompile(`^https?://`)
