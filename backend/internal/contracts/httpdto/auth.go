package httpdto

// LoginRequest is the only accepted login body. Unknown fields are rejected.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// SessionUser matches the frontend v2.1 contract. csrfToken is the agreed
// extension: the client keeps it in memory only and echoes it in the
// X-CSRF-Token header on mutations.
type SessionUser struct {
	ID             string  `json:"id"`
	Username       string  `json:"username"`
	Role           string  `json:"role"`
	AssignedWardID *string `json:"assignedWardId"`
	CSRFToken      string  `json:"csrfToken"`
}
