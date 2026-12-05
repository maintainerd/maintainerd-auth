package oauth

// subjectTokenTypeJWT is the RFC 8693 subject_token_type for a generic JWT.
// A workload identity federation exchange presents an external OIDC token with
// this subject_token_type.
const subjectTokenTypeJWT = "urn:ietf:params:oauth:token-type:jwt" // #nosec G101 -- a protocol identifier or name, not a credential
