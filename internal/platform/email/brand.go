package email

import (
	"context"
	"reflect"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// Brand is what a tenant's active theme gives to its emails (UIX-388).
type Brand struct {
	// LogoURL is empty when the theme has no logo of its own. A source may give
	// the path of an uploaded picture; BrandFrom makes it absolute.
	LogoURL     string
	CompanyName string
	// Color is the main colour, TextColor one that can be read on it.
	Color     string
	TextColor string
}

// DefaultBrand is the look of a tenant that changed nothing. It is the main
// colour of maintainerd-ui, which has the look of the apps.
var DefaultBrand = Brand{CompanyName: "Maintainerd", Color: "#1e4bc8", TextColor: "#ffffff"}

// BrandSource knows the look of a tenant. A template source that is one too
// gives it to every email; from any other the emails have the default look.
type BrandSource interface {
	EmailBrand(ctx context.Context, tenantID int64) Brand
}

// BrandFrom asks source for the tenant's look.
func BrandFrom(ctx context.Context, source any, tenantID int64) Brand {
	brand := DefaultBrand
	s, ok := source.(BrandSource)
	if !ok {
		return brand
	}
	own := s.EmailBrand(ctx, tenantID)
	brand.LogoURL = absoluteURL(own.LogoURL)
	if own.CompanyName != "" {
		brand.CompanyName = own.CompanyName
	}
	if own.Color != "" && own.TextColor != "" {
		brand.Color, brand.TextColor = own.Color, own.TextColor
	}
	return brand
}

// absoluteURL gives an uploaded picture the address a mail program can load it
// from.
func absoluteURL(raw string) string {
	if !strings.HasPrefix(raw, "/") {
		return raw
	}
	return strings.TrimRight(config.AppPublicHostname, "/") + "/api/v1" + raw
}

// withBrand puts the brand beside the values a sender fills a template with. A
// logo of the theme goes before the one of the email settings.
func withBrand(brand Brand, data any) map[string]any {
	values := map[string]any{}
	v := reflect.Indirect(reflect.ValueOf(data))
	switch v.Kind() { //nolint:exhaustive // a template takes its values from a struct or a map
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() {
				values[f.Name] = v.Field(i).Interface()
			}
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			values[key.String()] = v.MapIndex(key).Interface()
		}
	}
	if brand.LogoURL != "" {
		values["LogoURL"] = brand.LogoURL
	}
	values["CompanyName"] = brand.CompanyName
	values["BrandColor"] = brand.Color
	values["BrandTextColor"] = brand.TextColor
	return values
}
