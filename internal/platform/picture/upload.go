package picture

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

// FormField is the multipart field an image arrives in.
const FormField = "file"

// FromRequest reads, bounds and decodes the image of a multipart upload. It has
// written the answer itself when it reports false.
//
// The body is bounded by MaxBytesReader BEFORE anything reads it, so an
// oversized upload is refused as it arrives. Checking the size only after
// reading would still require buffering the whole thing first, which is the
// cheap way to exhaust memory on a service with a million users.
func FromRequest(w http.ResponseWriter, r *http.Request) (*Picture, bool) {
	// +1 KiB of headroom for the multipart envelope, so a file exactly at the
	// limit is not rejected for its boundary and headers.
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytes+1024)
	if err := r.ParseMultipartForm(MaxBytes + 1024); err != nil { // #nosec G120 -- bounded by MaxBytesReader above
		// Distinguish "too big" from "not a multipart body at all": reporting
		// every parse failure as 413 sent operators hunting for an oversized
		// image when the client had only labelled the request wrongly.
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			resp.Error(w, http.StatusRequestEntityTooLarge, "The image is larger than the "+strconv.Itoa(MaxBytes>>20)+" MiB limit")
			return nil, false
		}
		resp.Error(w, http.StatusBadRequest,
			"The upload could not be read as a multipart form. Send the image as multipart/form-data in the \""+FormField+"\" field.")
		return nil, false
	}
	defer func() {
		// ParseMultipartForm spills to temp files above its memory budget; without
		// this they survive the request.
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	file, _, err := r.FormFile(FormField)
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "No file was uploaded in the \""+FormField+"\" field")
		return nil, false
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "The uploaded file could not be read")
		return nil, false
	}

	picture, err := Decode(data)
	if err != nil {
		var invalid *apperror.ValidationError
		if errors.As(err, &invalid) {
			resp.Error(w, http.StatusBadRequest, invalid.Reason)
			return nil, false
		}
		resp.HandleServiceError(w, r, "Failed to upload the image", err)
		return nil, false
	}
	return picture, true
}
