package branding

import "encoding/json"

// SystemBrandingThemeDefault is the canonical seeded payload for an undeletable
// system branding theme.
type SystemBrandingThemeDefault struct {
	Name     string
	Metadata string
	Active   bool
}

// SystemBrandingThemeDefaults returns the three system themes that every tenant
// receives: default, light, and dark.
//
// A theme holds only what it changes (UIX-387). The look itself is in the
// maintainerd-ui package, for every app that uses it: "default" changes
// nothing, "dark" only says that it is dark, and "light" has a light top bar.
func SystemBrandingThemeDefaults() []SystemBrandingThemeDefault {
	return []SystemBrandingThemeDefault{
		{Name: "default", Metadata: systemThemeMetadata("light", nil), Active: true},
		{Name: "light", Metadata: systemThemeMetadata("light", lightTopBar), Active: false},
		{Name: "dark", Metadata: systemThemeMetadata("dark", nil), Active: false},
	}
}

// lightTopBar is all the "light" theme changes: the bar is dark by default.
var lightTopBar = map[string]any{
	"colors": map[string]any{
		"topPanelBackground": "#ffffff",
		"topPanelBorder":     "#e2e8f0",
		"topPanelText":       "#0f172a",
	},
	"components": map[string]any{
		"topPanelControl":         topBarPart(nil),
		"topPanelDropdownTrigger": topBarPart(map[string]any{"borderColor": "#e2e8f0"}),
		"topPanelSearchTrigger":   topBarPart(map[string]any{"borderColor": "#e2e8f0"}),
		"topPanelProfileTrigger":  topBarPart(map[string]any{"textColor": "#0f172a"}),
	},
}

func topBarPart(own map[string]any) map[string]any {
	part := map[string]any{
		"background": "rgba(15,23,42,0.04)",
		"hoverColor": "rgba(15,23,42,0.08)",
		"textColor":  "#334155",
	}
	for key, value := range own {
		part[key] = value
	}
	return part
}

func systemThemeMetadata(mode string, changes map[string]any) string {
	payload := map[string]any{
		// Branding preferences (no dedicated columns, the metadata owns them).
		"layout":                   "centered",
		"mode":                     mode,
		"logo_label":               "Maintainerd-Auth",
		"logo_detail":              "Identity and Access Management",
		"show_logo_label":          true,
		"identity_logo_label":      "Maintainerd",
		"identity_show_logo_label": true,
		"login_form_logo_detail":   "Open-source Cloud Platform",
		// Brand sits above the card by default, so the logo reads as the page's
		// identity rather than as a row inside the form.
		"login_form_logo_placement": "above-form",
		// The picture of the layouts that have a picture panel, and of the band
		// above the form on a phone (UIX-375).
		"split_showcase_visual_style": "layered-shield",
	}
	for key, value := range changes {
		payload[key] = value
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		panic(err)
	}
	return string(data)
}
