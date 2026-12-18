package event

// platformFeedTypes are the events after which a decision Authorize gave, or a
// policy bundle GetMyPolicyBundle served, may be wrong: everything the PDP reads
// (policies and their links, roles, role permissions, the APIs and services
// they hang off, and the status of users and services).
var platformFeedTypes = map[string]bool{
	EventTypeIAMPolicyUpdated:         true,
	EventTypePolicyDeleted:            true,
	EventTypeIAMServicePolicyAssigned: true,
	EventTypeIAMServicePolicyRemoved:  true,
	EventTypeIAMRolePolicyAttached:    true,
	EventTypeIAMRolePolicyDetached:    true,
	EventTypeRoleUpdated:              true,
	EventTypeRoleDeleted:              true,
	EventTypeRolePermissionsChanged:   true,
	EventTypePermissionUpdated:        true,
	EventTypePermissionDeleted:        true,
	EventTypeAPIStatusChanged:         true,
	EventTypeAPIDeleted:               true,
	EventTypeServiceStatusChanged:     true,
	EventTypeServiceDeleted:           true,
	EventTypeUserRoleAssigned:         true,
	EventTypeUserRoleRemoved:          true,
	EventTypeUserStatusChanged:        true,
	EventTypeUserDeleted:              true,
}

// PlatformFeed is the ecosystem's IAM change feed (IAM-032): with it on, every
// tenant's platformFeedTypes events are written and published to the broker,
// whatever the tenant's own listeners, routes or switches say, the way AWS
// sends every account's IAM changes to EventBridge. The platform's services
// bind to the broker; nothing in a tenant can mute it. Off is the standalone
// behaviour: tenants opt in per route.
type PlatformFeed bool

// Carries reports whether the feed is on and carries eventType.
func (f PlatformFeed) Carries(eventType string) bool {
	return bool(f) && platformFeedTypes[eventType]
}
