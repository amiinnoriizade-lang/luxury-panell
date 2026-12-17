package httpapi

import "testing"

func TestRolePermissionMatrix(t *testing.T) {
	tests := []struct {
		role, permission string
		want              bool
	}{
		{"owner", "administrators:list", true},
		{"owner", "administrators:write", true},
		{"admin", "administrators:list", true},
		{"admin", "administrators:write", false},
		{"reseller", "administrators:list", false},
		{"support", "administrators:list", false},
		{"read_only", "api_tokens:write", false},
		{"unknown", "administrators:list", false},
	}
	for _, tt := range tests {
		if got := roleAllows(tt.role, tt.permission); got != tt.want {
			t.Errorf("roleAllows(%q, %q)=%v, want %v", tt.role, tt.permission, got, tt.want)
		}
	}
}

func TestRoleAPIScopeMatrix(t *testing.T) {
	tests := []struct {
		role, scope string
		want        bool
	}{
		{"owner", "protocols:write", true},
		{"admin", "nodes:write", true},
		{"admin", "panel:read", true},
		{"support", "accounts:read", true},
		{"support", "accounts:write", false},
		{"read_only", "panel:read", true},
		{"read_only", "accounts:read", false},
		{"reseller", "accounts:write", false},
		{"unknown", "panel:read", false},
		{"owner", "unknown:scope", false},
	}
	for _, tt := range tests {
		if got := roleAllowsAPIScope(tt.role, tt.scope); got != tt.want {
			t.Errorf("roleAllowsAPIScope(%q, %q)=%v, want %v", tt.role, tt.scope, got, tt.want)
		}
	}
}
