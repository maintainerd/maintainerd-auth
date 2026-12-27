package user

import (
	"context"
	"strings"
)

// computeFullname derives a display string for a user from their Profile.
// Order of preference: Profile.DisplayName → FirstName + LastName → FirstName.
// Returns empty string when Profile is nil or has no usable name fields.
func computeFullname(user *User) string {
	if user == nil || user.Profile == nil {
		return ""
	}
	p := user.Profile
	if p.DisplayName != nil && strings.TrimSpace(*p.DisplayName) != "" {
		return strings.TrimSpace(*p.DisplayName)
	}
	parts := []string{}
	if strings.TrimSpace(p.FirstName) != "" {
		parts = append(parts, strings.TrimSpace(p.FirstName))
	}
	if p.LastName != nil && strings.TrimSpace(*p.LastName) != "" {
		parts = append(parts, strings.TrimSpace(*p.LastName))
	}
	return strings.Join(parts, " ")
}

// namedUsers is a UserRepository whose single lookups fill Fullname from the
// default profile. users has no name of its own, so without it a caller such as
// the tenant members list shows a blank one.
type namedUsers struct {
	UserRepository
	profiles ProfileRepository
}

// WithNames wraps users so FindByID and FindByUUID also carry the person's name.
func WithNames(users UserRepository, profiles ProfileRepository) UserRepository {
	return namedUsers{UserRepository: users, profiles: profiles}
}

func (r namedUsers) FindByID(ctx context.Context, id any, preloads ...string) (*User, error) {
	return r.named(ctx)(r.UserRepository.FindByID(ctx, id, preloads...))
}

func (r namedUsers) FindByUUID(ctx context.Context, id any, preloads ...string) (*User, error) {
	return r.named(ctx)(r.UserRepository.FindByUUID(ctx, id, preloads...))
}

// named adds the name; a profile that cannot be read leaves the user as it is.
func (r namedUsers) named(ctx context.Context) func(*User, error) (*User, error) {
	return func(u *User, err error) (*User, error) {
		if err != nil || u == nil {
			return u, err
		}
		if profile, perr := r.profiles.FindDefaultByUserID(ctx, u.UserID); perr == nil && profile != nil {
			u.Fullname = profileFullname(profile)
		}
		return u, nil
	}
}

// hydrateProfileTransients copies values from related models into the profile's
// non-persisted (transient) fields so existing API/handler code paths keep
// returning the data they used to. Should be called after loading a Profile
// with its User and (optionally) UserSetting preloaded.
func hydrateProfileTransients(p *Profile, user *User, settings *UserSetting) {
	if p == nil {
		return
	}
	if user != nil && user.Email != "" {
		email := user.Email
		p.Email = &email
	}
	if settings != nil {
		p.Timezone = settings.Timezone
		p.Language = settings.Locale
	}
}

// hydrateUserSettingTransients mirrors Locale → PreferredLanguage on a UserSetting
// for API compatibility. PreferredLanguage was removed from the schema; Locale
// (BCP-47) is the single source of truth.
func hydrateUserSettingTransients(s *UserSetting) {
	if s == nil {
		return
	}
	s.PreferredLanguage = s.Locale
}
