package model

import "time"

// Invitation is a single-use link that lets someone make their own account
// (#122). Only the SHA-256 of its token is stored.
type Invitation struct {
	ID         int        `gorm:"primaryKey" json:"id"`
	TokenHash  string     `gorm:"index" json:"-"`
	Role       string     `json:"role"`
	Note       string     `json:"note"` // who it is for
	TTLHours   int        `json:"-"`
	Status     string     `json:"status"`
	CreatedBy  int        `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedBy int        `json:"accepted_by,omitempty"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
}

func (*Invitation) TableName() string { return "invitations" }

// States of an invitation. InvitationExpired is never stored.
const (
	InvitationPending  = "pending"
	InvitationAccepted = "accepted"
	InvitationRevoked  = "revoked"
	InvitationExpired  = "expired"
)
