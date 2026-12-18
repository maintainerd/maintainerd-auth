package iam

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// BenchmarkAuthorize_PolicySet50x20 is one user decision over a cached set of
// 50 policies of 20 statements, the TST-026 case 6 shape (IAM-034).
func BenchmarkAuthorize_PolicySet50x20(b *testing.B) {
	policies := make([]Policy, 0, 50)
	for p := range 50 {
		stmts := make([]string, 0, 20)
		for s := range 20 {
			stmts = append(stmts, fmt.Sprintf(`{"sid":"P%dS%d","effect":"allow","action":["svc%d:op%d"],"resource":["mrn:svc%d:acme::thing/%d/*"]}`, p, s, p, s, p, s))
		}
		policies = append(policies, Policy{PolicyUUID: uuid.New(), Status: "active", UpdatedAt: time.Now(),
			Document: datatypes.JSON(`{"version":"v1","statement":[` + strings.Join(stmts, ",") + `]}`)})
	}
	c, _ := newPolicySetCache(b)
	svc := NewServiceAuthorizationService(&mockServiceRepo{}, &mockServicePolicyRepo{}, &countingRolePolicyRepo{policies: policies}, c, time.Minute)
	req := AuthzRequest{Principal: uuid.NewString(), PrincipalType: PrincipalTypeUser, Action: "svc49:op19", Resource: "mrn:svc49:acme::thing/19/x", TenantID: 7}
	if !svc.Authorize(context.Background(), req).Allowed {
		b.Fatal("the benchmark request must be allowed")
	}
	b.ResetTimer()
	for b.Loop() {
		if !svc.Authorize(context.Background(), req).Allowed {
			b.Fatal("denied")
		}
	}
}
