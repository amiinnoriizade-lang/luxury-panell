package httpapi

// rolePermissions is the central panel-level RBAC matrix. Resource ownership
// checks (especially reseller tenant isolation) must still be applied by
// resource handlers; a role grant alone never bypasses row-level scoping.
var rolePermissions = map[string]map[string]bool{
	"owner": {
		"administrators:list":  true,
		"administrators:write": true,
		"api_tokens:write":     true,
	},
	"admin": {
		"administrators:list": true,
		"api_tokens:write":    true,
	},
	"reseller":  {},
	"support":   {},
	"read_only": {},
}

func roleAllows(role, permission string) bool {
	permissions, ok := rolePermissions[role]
	return ok && permissions[permission]
}

func roleAllowsAPIScope(role, scope string) bool {
	switch role {
	case "owner":
		return validAPIScope(scope)
	case "admin":
		switch scope {
		case "panel:read", "nodes:read", "nodes:write",
			"accounts:read", "accounts:write",
			"protocols:read", "protocols:write":
			return true
		}
	case "support":
		return scope == "accounts:read"
	case "read_only":
		return scope == "panel:read"
		// Reseller tokens remain disabled until every account API enforces
		// reseller_id ownership in SQL; role labels alone are not isolation.
	}
	return false
}
