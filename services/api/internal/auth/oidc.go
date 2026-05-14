// Package auth verifies OIDC ID tokens and extracts tenant + user claims.
//
// Auth flow:
//
//	1. Web app does an Authorization Code + PKCE flow with Keycloak.
//	2. Web sends the resulting ID token as `Authorization: Bearer <jwt>`.
//	3. This middleware validates signature + audience + expiry, extracts
//	   `tenant_id` and `roles`, and attaches them to ctx.
//
// We do NOT trust the `email` claim for authz — only `tenant_id` (mapped from
// Keycloak group) and `roles`. The mapping is enforced in Keycloak's user
// federation rules; we only consume the result.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/fdi-iiot/services/common/pkg/tenancy"
)

// Verifier validates Bearer tokens.
type Verifier struct {
	v *oidc.IDTokenVerifier
}

// NewVerifier resolves the OIDC discovery endpoint and prepares a token verifier.
func NewVerifier(ctx context.Context, issuer, audience string) (*Verifier, error) {
	if issuer == "" || audience == "" {
		return nil, errors.New("auth: issuer and audience are required")
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	return &Verifier{
		v: provider.Verifier(&oidc.Config{ClientID: audience}),
	}, nil
}

// claims is the subset of token claims we care about.
type claims struct {
	Sub       string   `json:"sub"`
	Email     string   `json:"email"`
	TenantID  string   `json:"tenant_id"`
	Roles     []string `json:"roles"`
	IssuedAt  int64    `json:"iat"`
	ExpiresAt int64    `json:"exp"`
}

// Principal is the authenticated identity carried in request context.
type Principal struct {
	Subject string
	Email   string
	Tenant  tenancy.TenantID
	Roles   []string
}

// HasRole reports whether the principal has the named role.
func (p Principal) HasRole(r string) bool {
	for _, x := range p.Roles {
		if x == r {
			return true
		}
	}
	return false
}

type principalKey struct{}

// FromContext returns the Principal carried in ctx.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Middleware verifies the Bearer token on every request. Set `optional=true`
// for endpoints that may be unauthenticated (eg. healthz).
func (v *Verifier) Middleware(optional bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if h == "" {
				if optional {
					next.ServeHTTP(w, r)
					return
				}
				http.Error(w, "missing authorization", http.StatusUnauthorized)
				return
			}
			tok := strings.TrimPrefix(h, "Bearer ")
			if tok == h {
				http.Error(w, "invalid authorization scheme", http.StatusUnauthorized)
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()

			idt, err := v.v.Verify(ctx, tok)
			if err != nil {
				http.Error(w, "invalid token: "+err.Error(), http.StatusUnauthorized)
				return
			}
			var c claims
			if err := idt.Claims(&c); err != nil {
				http.Error(w, "bad token claims", http.StatusUnauthorized)
				return
			}
			tenant, err := tenancy.Parse(c.TenantID)
			if err != nil {
				http.Error(w, "missing or invalid tenant_id claim", http.StatusForbidden)
				return
			}
			p := Principal{
				Subject: c.Sub,
				Email:   c.Email,
				Tenant:  tenant,
				Roles:   c.Roles,
			}
			rctx := context.WithValue(r.Context(), principalKey{}, p)
			rctx = tenancy.WithTenant(rctx, tenant)
			next.ServeHTTP(w, r.WithContext(rctx))
		})
	}
}

// RequireRole returns 403 unless the principal has the role.
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := FromContext(r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			if !p.HasRole(role) {
				http.Error(w, "forbidden: missing role "+role, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
