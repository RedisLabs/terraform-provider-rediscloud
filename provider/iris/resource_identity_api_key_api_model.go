package iris

type identityAPIKeyCreateRequest struct {
	ExpiresAt *int64          `json:"expiresAt,omitempty"`
	Grants    []identityGrant `json:"grants,omitempty"`
	Name      *string         `json:"name,omitempty"`
	UserID    *string         `json:"userId,omitempty"`
}
type identityAPIKeyUpdateRequest struct {
	ExpiresAt *int64          `json:"expiresAt,omitempty"`
	Grants    []identityGrant `json:"grants,omitempty"`
	Name      *string         `json:"name,omitempty"`
}
type identityAPIKeyResponse struct {
	CreatedAt *int64                   `json:"createdAt"`
	ExpiresAt *int64                   `json:"expiresAt"`
	Grants    *[]identityGrantResponse `json:"grants"`
	KeyID     *string                  `json:"keyId"`
	Name      *string                  `json:"name"`
	TenantID  *string                  `json:"tenantId"`
	Token     *string                  `json:"token"`
	UserID    *string                  `json:"userId"`
}
