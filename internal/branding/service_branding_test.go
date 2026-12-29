package branding

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func newBrandingSvc(repo *mockBrandingRepo) BrandingService {
	return must(NewBrandingService(repo, discardAudit()))
}

func testBrandingMetadata(values map[string]any) datatypes.JSON {
	data, err := json.Marshal(values)
	if err != nil {
		panic(err)
	}
	return datatypes.JSON(data)
}

// ---------------------------------------------------------------------------
// Get
// ---------------------------------------------------------------------------

func TestBrandingService_Get(t *testing.T) {
	t.Run("finds active record", func(t *testing.T) {
		id := uuid.New()
		svc := newBrandingSvc(&mockBrandingRepo{
			findActiveFn: func(tid int64) (*Branding, error) {
				return &Branding{BrandingUUID: id, TenantID: tid, CompanyName: "Acme", IsActive: true}, nil
			},
		})
		res, err := svc.Get(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, id, res.BrandingUUID)
		assert.Equal(t, "Acme", res.CompanyName)
	})

	t.Run("FindActive error", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findActiveFn: func(_ int64) (*Branding, error) { return nil, errors.New("db err") },
		})
		_, err := svc.Get(context.Background(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "db err")
	})
}

func TestBrandingService_GetPublicByID(t *testing.T) {
	t.Run("returns tenant-owned public branding", func(t *testing.T) {
		id := uuid.New()
		svc := newBrandingSvc(&mockBrandingRepo{
			findByIDFn: func(got any) (*Branding, error) {
				assert.Equal(t, int64(7), got)
				return &Branding{
					BrandingUUID: id,
					TenantID:     1,
					Name:         "client",
					CompanyName:  "Client App",
					Metadata: testBrandingMetadata(map[string]any{
						BrandingMetadataLogoLabel:     "Client",
						BrandingMetadataShowLogoLabel: true,
					}),
				}, nil
			},
		})

		res, err := svc.GetPublicByID(context.Background(), 1, 7)
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, id, res.BrandingUUID)
		assert.Equal(t, "Client App", res.CompanyName)
		assert.Equal(t, "Client", res.LogoLabel)
	})

	t.Run("rejects branding from another tenant", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByIDFn: func(any) (*Branding, error) {
				return &Branding{BrandingUUID: uuid.New(), TenantID: 2, CompanyName: "Other"}, nil
			},
		})

		_, err := svc.GetPublicByID(context.Background(), 1, 7)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "branding not found")
	})
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

func TestBrandingService_Update(t *testing.T) {
	t.Run("success with existing record", func(t *testing.T) {
		existing := &Branding{BrandingUUID: uuid.New(), TenantID: 1}
		svc := newBrandingSvc(&mockBrandingRepo{
			findByTenantIDFn: func(_ int64) (*Branding, error) { return existing, nil },
			createOrUpdateFn: func(e *Branding) (*Branding, error) { return e, nil },
		})
		res, err := svc.Update(context.Background(), 1,
			"", "Acme", "https://logo.png", "https://favicon.ico",
			testBrandingMetadata(map[string]any{
				BrandingMetadataLayout:        "centered",
				BrandingMetadataLogoLabel:     "Acme IAM",
				BrandingMetadataShowLogoLabel: true,
				"colors":                      map[string]string{"primary": "#111"},
			}),
			"https://support", "https://privacy", "https://terms",
		)
		require.NoError(t, err)
		assert.Equal(t, "Acme", res.CompanyName)
		assert.Equal(t, "Acme IAM", res.LogoLabel)
		assert.True(t, res.ShowLogoLabel)
		assert.Equal(t, "https://logo.png", res.LogoURL)
		assert.JSONEq(t, `{"layout":"centered","logo_label":"Acme IAM","show_logo_label":true,"colors":{"primary":"#111"}}`, string(res.Metadata))
		assert.Equal(t, "https://support", res.SupportURL)
		assert.Equal(t, "centered", res.Layout)
	})

	t.Run("auto-creates then updates", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByTenantIDFn: func(_ int64) (*Branding, error) { return nil, nil },
			createFn: func(e *Branding) (*Branding, error) {
				e.BrandingUUID = uuid.New()
				return e, nil
			},
			createOrUpdateFn: func(e *Branding) (*Branding, error) { return e, nil },
		})
		res, err := svc.Update(context.Background(), 1, "", "X", "", "", datatypes.JSON(nil), "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "X", res.CompanyName)
		assert.Equal(t, "X", res.LogoLabel)
	})

	t.Run("getOrCreate error", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByTenantIDFn: func(_ int64) (*Branding, error) { return nil, errors.New("db") },
		})
		_, err := svc.Update(context.Background(), 1, "", "", "", "", datatypes.JSON(nil), "", "", "")
		require.Error(t, err)
	})

	// DAT-013: an edit writes only the theme fields it was given; a concurrent
	// logo upload or activation is not reverted by a stale full-row save.
	t.Run("writes only the edited columns", func(t *testing.T) {
		var got map[string]any
		svc := newBrandingSvc(&mockBrandingRepo{
			findByTenantIDFn: func(_ int64) (*Branding, error) {
				return &Branding{BrandingID: 3, TenantID: 1, LogoData: []byte("stale"), IsActive: true}, nil
			},
			createOrUpdateFn: func(*Branding) (*Branding, error) {
				t.Fatal("an edit must not save the whole row")
				return nil, nil
			},
			updateByIDFn: func(id, data any) (*Branding, error) {
				assert.Equal(t, int64(3), id)
				got = data.(map[string]any)
				return nil, nil
			},
		})
		_, err := svc.Update(context.Background(), 1, "n", "c", "", "", datatypes.JSON(nil), "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "n", got["name"])
		for _, col := range []string{"logo_data", "logo_content_type", "is_active", "is_system", "metadata"} {
			assert.NotContains(t, got, col)
		}
	})

	t.Run("update error", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByTenantIDFn: func(_ int64) (*Branding, error) {
				return &Branding{BrandingUUID: uuid.New(), TenantID: 1}, nil
			},
			updateByIDFn: func(_, _ any) (*Branding, error) {
				return nil, errors.New("save err")
			},
		})
		_, err := svc.Update(context.Background(), 1, "", "", "", "", datatypes.JSON(nil), "", "", "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "save err")
	})
}

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

func TestBrandingService_Create(t *testing.T) {
	t.Run("stores selected layout", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			createFn: func(e *Branding) (*Branding, error) {
				e.BrandingUUID = uuid.New()
				return e, nil
			},
		})

		res, err := svc.Create(context.Background(), 1, "Acme", "Acme", "", "",
			testBrandingMetadata(map[string]any{
				BrandingMetadataLayout:        "split",
				BrandingMetadataLogoLabel:     "Acme IAM",
				BrandingMetadataShowLogoLabel: true,
			}),
			"", "", "")
		require.NoError(t, err)
		assert.Equal(t, "split", res.Layout)
		assert.Equal(t, "Acme IAM", res.LogoLabel)
		assert.True(t, res.ShowLogoLabel)
	})

	t.Run("defaults omitted layout to centered", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			createFn: func(e *Branding) (*Branding, error) { return e, nil },
		})

		res, err := svc.Create(context.Background(), 1, "Acme", "Acme", "", "", nil, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "centered", res.Layout)
		assert.Equal(t, "Acme", res.LogoLabel)
	})

	t.Run("rejects unsupported layout", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{})
		_, err := svc.Create(context.Background(), 1, "Acme", "Acme", "", "",
			testBrandingMetadata(map[string]any{BrandingMetadataLayout: "sidebar"}),
			"", "", "")
		require.Error(t, err)
	})
}

// ---------------------------------------------------------------------------
// UpdateByUUID
// ---------------------------------------------------------------------------

func TestBrandingService_UpdateByUUID_Layout(t *testing.T) {
	id := uuid.New()

	t.Run("updates selected layout", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(_ uuid.UUID) (*Branding, error) {
				return &Branding{BrandingUUID: id, TenantID: 1, Metadata: testBrandingMetadata(map[string]any{BrandingMetadataLayout: "centered"})}, nil
			},
			createOrUpdateFn: func(e *Branding) (*Branding, error) { return e, nil },
		})

		res, err := svc.UpdateByUUID(context.Background(), id, 1, "Acme", "Acme", "", "",
			testBrandingMetadata(map[string]any{
				BrandingMetadataLayout:        "full_page",
				BrandingMetadataLogoLabel:     "Acme Console",
				BrandingMetadataShowLogoLabel: false,
			}),
			"", "", "")
		require.NoError(t, err)
		assert.Equal(t, "full_page", res.Layout)
		assert.Equal(t, "Acme Console", res.LogoLabel)
		assert.False(t, res.ShowLogoLabel)
	})

	t.Run("preserves layout when omitted", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(_ uuid.UUID) (*Branding, error) {
				return &Branding{BrandingUUID: id, TenantID: 1, Metadata: testBrandingMetadata(map[string]any{BrandingMetadataLayout: "split"})}, nil
			},
			createOrUpdateFn: func(e *Branding) (*Branding, error) { return e, nil },
		})

		res, err := svc.UpdateByUUID(context.Background(), id, 1, "Acme", "Acme", "", "", nil, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "split", res.Layout)
	})

	t.Run("preserves system theme name", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(_ uuid.UUID) (*Branding, error) {
				return &Branding{BrandingUUID: id, TenantID: 1, Name: "default", IsSystem: true}, nil
			},
			createOrUpdateFn: func(e *Branding) (*Branding, error) { return e, nil },
		})

		res, err := svc.UpdateByUUID(context.Background(), id, 1, "renamed-default", "Acme", "", "", nil, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "default", res.Name)
	})

	t.Run("rejects unsupported layout", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(_ uuid.UUID) (*Branding, error) {
				return &Branding{BrandingUUID: id, TenantID: 1}, nil
			},
		})

		_, err := svc.UpdateByUUID(context.Background(), id, 1, "Acme", "Acme", "", "",
			testBrandingMetadata(map[string]any{BrandingMetadataLayout: "sidebar"}),
			"", "", "")
		require.Error(t, err)
	})
}

// TST-013: the is_system check ran before the tenant scope, so deleting
// another tenant's system branding answered "system branding cannot be
// deleted" instead of the 404 a missing id gets.
func TestBrandingService_Delete_ForeignLooksMissing(t *testing.T) {
	del := func(b *Branding) error {
		return newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(uuid.UUID) (*Branding, error) { return b, nil },
		}).Delete(context.Background(), uuid.New(), 1)
	}
	foreign, missing := del(&Branding{TenantID: 2, IsSystem: true}), del(nil)
	require.Error(t, foreign)
	assert.Equal(t, missing, foreign)
	assert.Contains(t, del(&Branding{TenantID: 1, IsSystem: true}).Error(), "system branding cannot be deleted")
}

// ---------------------------------------------------------------------------
// RestoreSystem
// ---------------------------------------------------------------------------

func TestBrandingService_RestoreSystem(t *testing.T) {
	id := uuid.New()

	t.Run("restores seeded system theme without changing active state", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(_ uuid.UUID) (*Branding, error) {
				return &Branding{
					BrandingUUID:     id,
					TenantID:         1,
					Name:             "dark",
					IsSystem:         true,
					IsActive:         true,
					CompanyName:      "Changed",
					LogoURL:          "https://example.com/logo.png",
					LogoData:         []byte("logo"),
					LogoContentType:  "image/png",
					FaviconURL:       "https://example.com/favicon.ico",
					SupportURL:       "https://example.com/support",
					PrivacyPolicyURL: "https://example.com/privacy",
					Metadata:         testBrandingMetadata(map[string]any{BrandingMetadataLayout: "split", BrandingMetadataLogoLabel: "Changed"}),
				}, nil
			},
			updateByIDFn: func(_, data any) (*Branding, error) {
				cols := data.(map[string]any)
				assert.Nil(t, cols["logo_data"])
				assert.Contains(t, cols, "logo_data")
				assert.Equal(t, "", cols["logo_content_type"])
				assert.Equal(t, "", cols["logo_url"])
				assert.Equal(t, "Maintainerd", cols["company_name"])
				assert.NotContains(t, cols, "name", "a system theme keeps its name")
				assert.NotContains(t, cols, "is_active", "restore never touches activation")
				assert.NotContains(t, string(cols["metadata"].(datatypes.JSON)), `"colors"`, "a restored theme changes nothing about the look")
				return nil, nil
			},
		})

		res, err := svc.RestoreSystem(context.Background(), id, 1)
		require.NoError(t, err)
		assert.Equal(t, "centered", res.Layout)
		assert.Equal(t, "Maintainerd", res.CompanyName)
		assert.True(t, res.IsActive)
		assert.Contains(t, string(res.Metadata), `"mode": "dark"`)
	})

	t.Run("rejects custom theme", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(_ uuid.UUID) (*Branding, error) {
				return &Branding{BrandingUUID: id, TenantID: 1, Name: "Acme", IsSystem: false}, nil
			},
		})

		_, err := svc.RestoreSystem(context.Background(), id, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "only system branding themes")
	})

	t.Run("rejects unknown system theme", func(t *testing.T) {
		svc := newBrandingSvc(&mockBrandingRepo{
			findByUUIDFn: func(_ uuid.UUID) (*Branding, error) {
				return &Branding{BrandingUUID: id, TenantID: 1, Name: "custom-system", IsSystem: true}, nil
			},
		})

		_, err := svc.RestoreSystem(context.Background(), id, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "seeded default")
	})
}

// PLT-053: a theme name identifies the theme within its tenant, in any letter case.
func TestBrandingService_NameIsUniquePerTenant(t *testing.T) {
	id := uuid.New()
	existing := []Branding{
		{BrandingID: 1, TenantID: 1, Name: "Midnight", IsSystem: true},
		{BrandingID: 2, TenantID: 1, Name: "Acme"},
	}
	repo := func() *mockBrandingRepo {
		return &mockBrandingRepo{
			findAllByTenantIDFn: func(int64) ([]Branding, error) { return existing, nil },
			findByUUIDFn: func(uuid.UUID) (*Branding, error) {
				return &Branding{BrandingID: 3, BrandingUUID: id, TenantID: 1, Name: "Other"}, nil
			},
			createFn: func(e *Branding) (*Branding, error) { return e, nil },
		}
	}

	t.Run("create refuses a duplicate in any case", func(t *testing.T) {
		for _, name := range []string{"Acme", "acme", "  ACME  ", "midnight"} {
			_, err := newBrandingSvc(repo()).Create(context.Background(), 1, name, "", "", "", nil, "", "", "")
			var conflict *apperror.ConflictError
			require.ErrorAs(t, err, &conflict, name)
		}
	})

	t.Run("create accepts a new name, trimmed", func(t *testing.T) {
		res, err := newBrandingSvc(repo()).Create(context.Background(), 1, "  Fresh  ", "", "", "", nil, "", "", "")
		require.NoError(t, err)
		assert.Equal(t, "Fresh", res.Name)
	})

	t.Run("rename onto another theme is refused", func(t *testing.T) {
		_, err := newBrandingSvc(repo()).UpdateByUUID(context.Background(), id, 1, "aCmE", "", "", "", nil, "", "", "")
		var conflict *apperror.ConflictError
		require.ErrorAs(t, err, &conflict)
	})

	t.Run("keeping the own name is not a rename", func(t *testing.T) {
		r := repo()
		r.findAllByTenantIDFn = func(int64) ([]Branding, error) {
			return append(existing, Branding{BrandingID: 3, TenantID: 1, Name: "Other"}, Branding{BrandingID: 4, TenantID: 1, Name: "other"}), nil
		}
		_, err := newBrandingSvc(r).UpdateByUUID(context.Background(), id, 1, "Other", "", "", "", nil, "", "", "")
		require.NoError(t, err)
	})
}
