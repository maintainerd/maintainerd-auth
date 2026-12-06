package shared

// RegistrationFlowRef is the cross-domain view of a registration_flows row: the
// client it registers into and whether it is active. idp owns the table and
// hands these out (ADR-0005).
type RegistrationFlowRef struct {
	RegistrationFlowID int64
	ClientID           int64
	Status             string
}
