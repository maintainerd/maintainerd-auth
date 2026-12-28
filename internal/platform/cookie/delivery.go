package cookie

import (
	"context"
	"net/http"
)

// A browser app asks for its tokens as httpOnly cookies instead of in the
// response body with this header.
const (
	DeliveryHeader = "X-Token-Delivery"
	DeliveryCookie = "cookie"
)

type deliveryContextKey struct{}

// ContextWithDelivery marks ctx when the request's headers ask for cookie
// delivery, so a service can tell a browser sign-in at this server from an API
// caller.
func ContextWithDelivery(ctx context.Context, header http.Header) context.Context {
	if header.Get(DeliveryHeader) != DeliveryCookie {
		return ctx
	}
	return context.WithValue(ctx, deliveryContextKey{}, true)
}

// DeliveryFromContext reports whether the request's tokens leave as cookies.
func DeliveryFromContext(ctx context.Context) bool {
	marked, _ := ctx.Value(deliveryContextKey{}).(bool)
	return marked
}
