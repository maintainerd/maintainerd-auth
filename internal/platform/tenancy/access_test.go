package tenancy

import (
	"errors"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

func TestActorAccess(t *testing.T) {
	var unauthorized *apperror.UnauthorizedError
	var notFound *apperror.NotFoundError
	var forbidden *apperror.ForbiddenError
	for _, tc := range []struct {
		name        string
		actorFound  bool
		ids         []int64
		targetFound bool
		target      int64
		want        any
	}{
		{"no actor", false, nil, true, 1, &unauthorized},
		{"no target", true, []int64{1}, false, 0, &notFound},
		{"no identities", true, nil, true, 1, &forbidden},
		{"other tenant", true, []int64{2}, true, 1, &forbidden},
		{"system identity is no override", true, []int64{1}, true, 9, &forbidden},
		{"own tenant", true, []int64{2, 1}, true, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ActorAccess(tc.actorFound, tc.ids, tc.targetFound, tc.target)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("want access, got %v", err)
				}
				return
			}
			if !errors.As(err, tc.want) {
				t.Fatalf("want %T, got %v", tc.want, err)
			}
		})
	}
}
