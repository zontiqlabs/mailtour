package api

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zontiqlabs/tourgarden/internal/db"
)

// newTenantKey returns a random tenant key with 256 bits of entropy.
func newTenantKey() string {
	return "tg_" + strings.ToLower(rand.Text()+rand.Text())
}

// newInboundTag returns 10 random characters of [a-z2-7].
func newInboundTag() string {
	return strings.ToLower(rand.Text()[:10])
}

func checkTimeZone(name string) error {
	if name == "" || name == "Local" {
		return badRequest("body: timeZone: not an IANA time zone")
	}
	if _, err := time.LoadLocation(name); err != nil {
		return badRequest("body: timeZone: not an IANA time zone")
	}
	return nil
}

func (s *Server) ListTenants(ctx context.Context, _ ListTenantsRequestObject) (ListTenantsResponseObject, error) {
	tenants, err := s.store.ListTenants(ctx)
	if err != nil {
		return nil, err
	}
	return ListTenants200JSONResponse{Items: mapSlice(tenants, toTenant)}, nil
}

func (s *Server) CreateTenant(ctx context.Context, req CreateTenantRequestObject) (CreateTenantResponseObject, error) {
	if err := checkTimeZone(req.Body.TimeZone); err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	key := newTenantKey()

	// The tag space is 32^10; retry the rare collision a few times.
	for range 5 {
		tenant, err := s.store.CreateTenant(ctx, db.CreateTenantParams{
			ID:         id,
			Name:       req.Body.Name,
			TimeZone:   req.Body.TimeZone,
			InboundTag: newInboundTag(),
			ApiKeyHash: hashKey(key),
		})
		if db.IsUniqueViolation(err, "tenants_inbound_tag_key") {
			continue
		}
		if err != nil {
			return nil, err
		}
		return CreateTenant201JSONResponse{Tenant: toTenant(tenant), ApiKey: key}, nil
	}
	return nil, errors.New("could not generate a unique inbound tag")
}

func (s *Server) GetTenant(ctx context.Context, req GetTenantRequestObject) (GetTenantResponseObject, error) {
	tenant, err := s.store.GetTenant(ctx, req.TenantId)
	if db.IsNotFound(err) {
		return nil, notFound("tenant")
	}
	if err != nil {
		return nil, err
	}
	return GetTenant200JSONResponse(toTenant(tenant)), nil
}

func (s *Server) UpdateTenant(ctx context.Context, req UpdateTenantRequestObject) (UpdateTenantResponseObject, error) {
	patch := req.Body
	if patch.TimeZone != nil {
		if err := checkTimeZone(*patch.TimeZone); err != nil {
			return nil, err
		}
	}
	if patch.Name != nil && *patch.Name == "" {
		return nil, badRequest("body: name: must not be empty")
	}

	var updated db.Tenant
	err := s.store.WithTx(ctx, func(q *db.Queries) error {
		tenant, err := q.GetTenantForUpdate(ctx, req.TenantId)
		if db.IsNotFound(err) {
			return notFound("tenant")
		}
		if err != nil {
			return err
		}
		params := db.UpdateTenantParams{ID: tenant.ID, Name: tenant.Name, TimeZone: tenant.TimeZone, Disabled: tenant.Disabled}
		if patch.Name != nil {
			params.Name = *patch.Name
		}
		if patch.TimeZone != nil {
			params.TimeZone = *patch.TimeZone
		}
		if patch.Disabled != nil {
			params.Disabled = *patch.Disabled
		}
		updated, err = q.UpdateTenant(ctx, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	return UpdateTenant200JSONResponse(toTenant(updated)), nil
}

func (s *Server) RotateTenantKey(ctx context.Context, req RotateTenantKeyRequestObject) (RotateTenantKeyResponseObject, error) {
	key := newTenantKey()
	n, err := s.store.SetTenantKeyHash(ctx, db.SetTenantKeyHashParams{ID: req.TenantId, ApiKeyHash: hashKey(key)})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, notFound("tenant")
	}
	return RotateTenantKey200JSONResponse{ApiKey: key}, nil
}

func (s *Server) GetCurrentTenant(ctx context.Context, _ GetCurrentTenantRequestObject) (GetCurrentTenantResponseObject, error) {
	return GetCurrentTenant200JSONResponse(toTenant(tenantFrom(ctx))), nil
}
