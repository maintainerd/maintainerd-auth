package branding

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

type fakeBrandImages struct {
	rows          map[uuid.UUID]*BrandImage
	deletedBefore time.Time
}

func (f *fakeBrandImages) Create(_ context.Context, i *BrandImage) error {
	f.rows[i.BrandImageUUID] = i
	return nil
}

func (f *fakeBrandImages) FindByUUID(_ context.Context, id uuid.UUID) (*BrandImage, error) {
	return f.rows[id], nil
}

func (f *fakeBrandImages) DeleteUnused(_ context.Context, _ int64, before time.Time) error {
	f.deletedBefore = before
	return nil
}

func brandImageRouter(t *testing.T) (http.Handler, *fakeBrandImages) {
	t.Helper()
	images := &fakeBrandImages{rows: map[uuid.UUID]*BrandImage{}}
	service, err := NewBrandImageService(images, discardAudit())
	require.NoError(t, err)
	handler := NewBrandImageHandler(service)
	r := chi.NewRouter()
	r.Post("/branding/images", func(w http.ResponseWriter, req *http.Request) {
		handler.Upload(w, req.WithContext(tenancy.With(req.Context(), &tenancy.Scope{TenantID: 7})))
	})
	r.Get("/public/branding/images/{image_id}", handler.Serve)
	return r, images
}

func upload(t *testing.T, r http.Handler, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "logo.png")
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)
	require.NoError(t, form.Close())
	req := httptest.NewRequest(http.MethodPost, "/branding/images", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestBrandImage_UploadThenServe(t *testing.T) {
	r, images := brandImageRouter(t)
	var logo bytes.Buffer
	require.NoError(t, png.Encode(&logo, image.NewRGBA(image.Rect(0, 0, 8, 8))))

	rec := upload(t, r, logo.Bytes())
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var answer struct{ Data BrandImageDTO }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &answer))
	require.True(t, shared.IsUploadedImage(answer.Data.URL), answer.Data.URL)
	require.Len(t, images.rows, 1)
	assert.WithinDuration(t, time.Now().Add(-unusedImageAge), images.deletedBefore, time.Minute, "a picture that waits for its form to be saved is kept")

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, answer.Data.URL, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, logo.Bytes(), rec.Body.Bytes())
	assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Contains(t, rec.Header().Get("Cache-Control"), "immutable")

	again := httptest.NewRequest(http.MethodGet, answer.Data.URL, nil)
	again.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, again)
	assert.Equal(t, http.StatusNotModified, rec.Code)
}

func TestBrandImage_RefusesWhatIsNotAPicture(t *testing.T) {
	r, images := brandImageRouter(t)
	rec := upload(t, r, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, images.rows)
}

func TestBrandImage_UnknownAddress(t *testing.T) {
	r, _ := brandImageRouter(t)
	for path, want := range map[string]int{
		"/public/branding/images/" + uuid.NewString(): http.StatusNotFound,
		"/public/branding/images/nope":                http.StatusBadRequest,
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, want, rec.Code, path)
	}
}

func TestBrandingRequest_Images(t *testing.T) {
	uploaded := shared.BrandImagePathPrefix + "images/" + uuid.NewString()
	request := func(logo string, metadata string) BrandingUpdateRequestDTO {
		return BrandingUpdateRequestDTO{Name: "Acme", Layout: "centered", LogoURL: logo, FaviconURL: logo, Metadata: datatypes.JSON(metadata)}
	}
	for name, logo := range map[string]string{
		"none": "", "uploaded": uploaded, "a link": "https://example.com/logo.png",
		// A theme with a logo from before v0.2.2 could not be saved again.
		"an older upload": "/public/branding/" + uuid.NewString() + "/logo",
	} {
		assert.NoError(t, request(logo, `{"logo_dark_url":"`+logo+`"}`).Validate(), name)
	}
	for _, bad := range []string{"javascript:alert(1)", "/public/branding/../../admin", "/etc/passwd", "ftp://example.com/logo.png"} {
		assert.Error(t, request(bad, `{}`).Validate(), bad)
		assert.Error(t, request("", `{"user_card_image_url":"`+bad+`"}`).Validate(), bad)
	}
}

func TestEmailBrand(t *testing.T) {
	theme := &Branding{CompanyName: "Acme", LogoURL: "https://example.com/logo.png", Metadata: datatypes.JSON(`{"colors":{"primary":"#ffdd00"}}`)}
	assert.Equal(t, email.Brand{CompanyName: "Acme", LogoURL: "https://example.com/logo.png", Color: "#ffdd00", TextColor: "#0f172a"}, emailBrand(theme))

	theme.Metadata = datatypes.JSON(`{"colors":{"primary":"red;background:url(x)"}}`)
	assert.Empty(t, emailBrand(theme).Color, "only a plain colour goes into an email")
}
