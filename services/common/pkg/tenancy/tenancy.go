// Package tenancy holds the multi-tenant primitives used across cloud services.
//
// Tenants are the unit of isolation: every gateway, site, user, and row in
// every telemetry hypertable carries a tenant_id. The database enforces it
// with row-level security; services enforce it again at the API layer as
// defense in depth.
package tenancy

import (
	"context"
	"errors"
	"regexp"
)

// TenantID is the canonical tenant identifier — lowercase alphanumeric with
// hyphens, 3..32 chars. It is part of MQTT topic names and certificate CNs,
// so the character set must be restrictive.
type TenantID string

var tenantPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{2,31}$`)

// Valid reports whether s is a well-formed tenant id.
func Valid(s string) bool { return tenantPattern.MatchString(s) }

// Parse validates s and returns it as a TenantID.
func Parse(s string) (TenantID, error) {
	if !Valid(s) {
		return "", ErrInvalidTenant
	}
	return TenantID(s), nil
}

type ctxKey struct{}

// WithTenant returns ctx carrying t.
func WithTenant(ctx context.Context, t TenantID) context.Context {
	return context.WithValue(ctx, ctxKey{}, t)
}

// FromContext extracts the tenant id, or returns ErrNoTenant if absent.
func FromContext(ctx context.Context) (TenantID, error) {
	v, ok := ctx.Value(ctxKey{}).(TenantID)
	if !ok || v == "" {
		return "", ErrNoTenant
	}
	return v, nil
}

// Errors.
var (
	ErrInvalidTenant = errors.New("tenancy: invalid tenant id")
	ErrNoTenant      = errors.New("tenancy: no tenant in context")
)
