package branding

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/picture"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// BrandImageHandler takes and serves the pictures.
type BrandImageHandler struct{ images BrandImageService }

// NewBrandImageHandler creates a BrandImageHandler.
func NewBrandImageHandler(images BrandImageService) *BrandImageHandler {
	return &BrandImageHandler{images: images}
}

// Upload stores a picture.
//
// POST /branding/images (multipart, field "file")
func (h *BrandImageHandler) Upload(w http.ResponseWriter, r *http.Request) {
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}
	image, ok := picture.FromRequest(w, r)
	if !ok {
		return
	}
	url, err := h.images.Upload(r.Context(), tenant.TenantID, image)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to upload the picture", err)
		return
	}
	resp.Created(w, BrandImageDTO{URL: url}, "Picture uploaded successfully")
}

// Serve sends a picture to anyone: it is on the sign-in page and in emails. The
// address belongs to these bytes for good, so a browser asks for it once.
//
// GET /public/branding/images/{image_id}
func (h *BrandImageHandler) Serve(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "image_id"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid picture UUID")
		return
	}
	image, err := h.images.Get(r.Context(), id)
	if err != nil {
		resp.HandleServiceError(w, r, "Picture not found", err)
		return
	}
	header := w.Header()
	header.Set("Cache-Control", "public, max-age=31536000, immutable")
	header.Set("ETag", `"`+image.ETag+`"`)
	if r.Header.Get("If-None-Match") == `"`+image.ETag+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	header.Set("Content-Type", image.ContentType)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	// The apps, a mail program and other sites that show a logo are other origins.
	header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	_, _ = w.Write(image.Data) // #nosec G705 -- decoded raster image, nosniff and CSP // nosemgrep
}
