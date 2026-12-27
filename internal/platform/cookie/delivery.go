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

// ContextWithDelivery returns r's context, marked when the caller asked for
// cookie delivery, so a service can tell a browser sign-in at this server from
// an API caller.
func ContextWithDelivery(r *http.Request) context.Context {
	if r.Header.Get(DeliveryHeader) != DeliveryCookie {
		return r.Context()
	}
	return context.WithValue(r.Context(), deliveryContextKey{}, true)
}

// DeliveryFromContext reports whether the request's tokens leave as cookies.
func DeliveryFromContext(ctx context.Context) bool {
	marked, _ := ctx.Value(deliveryContextKey{}).(bool)
	return marked
}
