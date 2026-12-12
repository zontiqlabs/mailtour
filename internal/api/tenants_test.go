package api_test

import (
	"regexp"
	"testing"

	"github.com/zontiqlabs/tourgarden/internal/api"
)

func TestTenants(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()

	if !regexp.MustCompile(`^[a-z2-7]{10}$`).MatchString(tenant.InboundTag) {
		t.Errorf("inbound tag %q does not match the contract", tenant.InboundTag)
	}
	if tenant.Disabled {
		t.Error("new tenant is disabled")
	}

	var got api.Tenant
	c.expect(200, c.do("GET", "/v1/tenants/"+tenant.Id.String(), masterKey, nil)).json(t, &got)
	if got.Name != "Acme Tours" || got.TimeZone != "Europe/Lisbon" {
		t.Errorf("got %+v", got)
	}

	var current api.Tenant
	c.expect(200, c.do("GET", "/v1/tenant", key, nil)).json(t, &current)
	if current.Id != tenant.Id {
		t.Errorf("current tenant %s, want %s", current.Id, tenant.Id)
	}

	var list api.TenantList
	c.expect(200, c.do("GET", "/v1/tenants", masterKey, nil)).json(t, &list)
	found := false
	for _, item := range list.Items {
		found = found || item.Id == tenant.Id
	}
	if !found {
		t.Error("new tenant not in list")
	}

	var updated api.Tenant
	c.expect(200, c.do("PATCH", "/v1/tenants/"+tenant.Id.String(), masterKey, map[string]any{
		"name": "Acme", "timeZone": "Asia/Tokyo",
	})).json(t, &updated)
	if updated.Name != "Acme" || updated.TimeZone != "Asia/Tokyo" || updated.InboundTag != tenant.InboundTag {
		t.Errorf("updated %+v", updated)
	}
}

func TestTenantValidation(t *testing.T) {
	c := newClient(t)
	tenant, _ := c.newTenant()

	c.expect(400, c.do("POST", "/v1/tenants", masterKey, map[string]any{"name": "X", "timeZone": "Mars/Base"}))
	c.expect(400, c.do("POST", "/v1/tenants", masterKey, map[string]any{"name": "", "timeZone": "UTC"}))
	c.expect(400, c.do("POST", "/v1/tenants", masterKey, map[string]any{"timeZone": "UTC"}))
	c.expect(400, c.do("POST", "/v1/tenants", masterKey, `{"name":`))
	c.expect(400, c.do("PATCH", "/v1/tenants/"+tenant.Id.String(), masterKey, map[string]any{"timeZone": "Nope"}))
	c.expect(400, c.do("GET", "/v1/tenants/not-a-uuid", masterKey, nil))
	c.expect(404, c.do("GET", "/v1/tenants/0190c3a0-0000-7000-8000-000000000000", masterKey, nil))
}

func TestAuth(t *testing.T) {
	c := newClient(t)
	tenant, key := c.newTenant()

	c.expect(401, c.do("GET", "/v1/tenants", "", nil))
	c.expect(401, c.do("GET", "/v1/tenants", key, nil))        // tenant key on a master operation
	c.expect(401, c.do("GET", "/v1/tenants", inboundKey, nil)) // inbound key on a master operation
	c.expect(401, c.do("GET", "/v1/tours", masterKey, nil))    // master key on a tenant operation
	c.expect(401, c.do("GET", "/v1/tours", "tg_nope", nil))
	c.expect(404, c.do("GET", "/v1/nowhere", masterKey, nil))
	c.expect(405, c.do("PUT", "/v1/tenants", masterKey, nil))

	// Rotating the key: the old one stops working at once.
	var rotated api.TenantApiKey
	c.expect(200, c.do("POST", "/v1/tenants/"+tenant.Id.String()+"/rotate-key", masterKey, nil)).json(t, &rotated)
	c.expect(401, c.do("GET", "/v1/tenant", key, nil))
	c.expect(200, c.do("GET", "/v1/tenant", rotated.ApiKey, nil))

	// A disabled tenant's key is refused.
	c.expect(200, c.do("PATCH", "/v1/tenants/"+tenant.Id.String(), masterKey, map[string]any{"disabled": true}))
	c.expect(401, c.do("GET", "/v1/tenant", rotated.ApiKey, nil))
}
