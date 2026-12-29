package branding

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
)

// EmailBrand reads what the tenant's active theme gives to an email. A theme
// that cannot be read never stops the mail: it goes out in the default look.
func (r *emailTemplateRepository) EmailBrand(ctx context.Context, tenantID int64) email.Brand {
	var theme Branding
	err := r.Conn(ctx).Select("company_name", "logo_url", "metadata").
		Where("tenant_id = ? AND is_active = true", tenantID).First(&theme).Error
	if err != nil {
		return email.Brand{}
	}
	return emailBrand(&theme)
}

// EmailBrand implements email.BrandSource for the mailer.
func (s *emailTemplateService) EmailBrand(ctx context.Context, tenantID int64) email.Brand {
	return email.BrandFrom(ctx, s.emailTemplateRepo, tenantID)
}

func emailBrand(theme *Branding) email.Brand {
	brand := email.Brand{CompanyName: theme.CompanyName, LogoURL: theme.LogoURL}
	var look struct {
		Colors struct {
			Primary string `json:"primary"`
		} `json:"colors"`
	}
	if json.Unmarshal(theme.Metadata, &look) == nil && hexColour.MatchString(look.Colors.Primary) {
		brand.Color = look.Colors.Primary
		brand.TextColor = readableOn(look.Colors.Primary)
	}
	return brand
}

var hexColour = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// readableOn returns white, or the dark ink where white cannot be read.
func readableOn(hex string) string {
	const white, ink = "#ffffff", "#0f172a"
	background := luminance(hex)
	if (luminance(white)+0.05)/(background+0.05) >= (background+0.05)/(luminance(ink)+0.05) {
		return white
	}
	return ink
}

// luminance is the relative luminance of WCAG 2.
func luminance(hex string) float64 {
	digits := strings.TrimPrefix(hex, "#")
	if len(digits) == 3 {
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	}
	var channel [3]float64
	for i := range channel {
		n, _ := strconv.ParseUint(digits[2*i:2*i+2], 16, 8)
		c := float64(n) / 255
		if c <= 0.04045 {
			channel[i] = c / 12.92
		} else {
			channel[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*channel[0] + 0.7152*channel[1] + 0.0722*channel[2]
}
