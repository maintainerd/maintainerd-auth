package migration

// CreateBrandImagesTable stores the pictures an organization uploads for its
// themes and applications (UIX-386): logos, the browser tab icon, the sign-in
// picture. Like profile_pictures it is a side table, so that reading a theme
// never reads a picture.
//
// A row is never changed. A new picture is a new row with a new address, so the
// address can be cached for good, and a theme that is not saved yet never
// changes what people see. Rows that nothing uses are removed after a day.
var CreateBrandImagesTable = Migration{`
CREATE TABLE IF NOT EXISTS brand_images (
    brand_image_id    BIGSERIAL PRIMARY KEY,
    brand_image_uuid  UUID NOT NULL UNIQUE,
    tenant_id         BIGINT NOT NULL REFERENCES tenants(tenant_id) ON DELETE CASCADE,
    data              BYTEA NOT NULL,
    -- Established by decoding the upload, never the type the client sent.
    content_type      VARCHAR(64) NOT NULL,
    etag              VARCHAR(64) NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_brand_images_size CHECK (octet_length(data) <= 2097152),
    -- No SVG: it can carry script, and it would run on this origin.
    CONSTRAINT chk_brand_images_type CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp', 'image/gif'))
);
CREATE INDEX IF NOT EXISTS idx_brand_images_tenant_created ON brand_images (tenant_id, created_at);
`}
