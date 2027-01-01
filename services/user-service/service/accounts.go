package service

// What the admin pages do with accounts and invitations (#122). The rules on
// who may do it are in route/accounts.go.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"gorm.io/gorm"
)

var (
	ErrNoAccount    = errors.New("no such account")
	ErrNoInvitation = errors.New("the invitation is used, revoked or expired, or never existed")
	ErrNameTaken    = errors.New("the name is taken")
)

// maxInvitationsListed bounds the list; the oldest are left out.
const maxInvitationsListed = 200

// AccountAdmin is the part of UserService behind the admin pages.
type AccountAdmin interface {
	ListAccounts() ([]model.UserDBModel, error)
	// SetAccess saves the account's role and status, and tells the other
	// services.
	SetAccess(id int, role, status string) error
	SignedIn(id int) error

	ListInvitations() ([]model.Invitation, error)
	// CreateInvitation stores inv with a new token and returns the token,
	// which can't be read again.
	CreateInvitation(inv model.Invitation) (model.Invitation, string, error)
	// RenewInvitation gives a pending or expired invitation a new token and
	// its full time. The old token stops working.
	RenewInvitation(id, by int) (model.Invitation, string, error)
	RevokeInvitation(id int) (model.Invitation, error)
	// OpenInvitation returns the invitation token belongs to, if it can
	// still be accepted.
	OpenInvitation(token string) (model.Invitation, error)
	// AcceptInvitation makes the account and uses up the invitation.
	AcceptInvitation(token string, account model.UserDBModel) (model.UserDBModel, error)
}

func (u *userService) ListAccounts() (list []model.UserDBModel, err error) {
	err = u.db.Omit("password").Order("id").Find(&list).Error
	return list, err
}

func (u *userService) SetAccess(id int, role, status string) error {
	result := u.db.Model(&model.UserDBModel{Id: id}).Select("role", "status").Updates(model.UserDBModel{Role: role, Status: status})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNoAccount
	}
	return u.SyncRoles()
}

func (u *userService) SignedIn(id int) error {
	return u.db.Model(&model.UserDBModel{Id: id}).UpdateColumn("last_login_at", time.Now()).Error
}

func newInvitationToken() (token, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(buf)
	return token, invitationHash(token), nil
}

func invitationHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// withState reports a pending invitation that ran out as expired.
func withState(inv model.Invitation) model.Invitation {
	if inv.Status == model.InvitationPending && !time.Now().Before(inv.ExpiresAt) {
		inv.Status = model.InvitationExpired
	}
	return inv
}

func (u *userService) ListInvitations() (list []model.Invitation, err error) {
	err = u.db.Order("id DESC").Limit(maxInvitationsListed).Find(&list).Error
	for i := range list {
		list[i] = withState(list[i])
	}
	return list, err
}

func (u *userService) CreateInvitation(inv model.Invitation) (model.Invitation, string, error) {
	token, hash, err := newInvitationToken()
	if err != nil {
		return inv, "", err
	}
	inv.ID, inv.TokenHash, inv.Status = 0, hash, model.InvitationPending
	inv.CreatedAt = time.Now()
	inv.ExpiresAt = inv.CreatedAt.Add(time.Duration(inv.TTLHours) * time.Hour)
	return inv, token, u.db.Create(&inv).Error
}

func (u *userService) RenewInvitation(id, by int) (model.Invitation, string, error) {
	token, hash, err := newInvitationToken()
	if err != nil {
		return model.Invitation{}, "", err
	}
	inv, err := u.invitation("id = ?", id)
	if err != nil {
		return inv, "", err
	}
	inv.TokenHash, inv.CreatedBy, inv.ExpiresAt = hash, by, time.Now().Add(time.Duration(inv.TTLHours)*time.Hour)
	// Only while pending: it may have been accepted in the meantime.
	return inv, token, pendingOnly(u.db, id, map[string]any{"token_hash": hash, "created_by": by, "expires_at": inv.ExpiresAt})
}

func (u *userService) RevokeInvitation(id int) (model.Invitation, error) {
	inv, err := u.invitation("id = ?", id)
	if err != nil {
		return inv, err
	}
	return inv, pendingOnly(u.db, id, map[string]any{"status": model.InvitationRevoked})
}

func (u *userService) OpenInvitation(token string) (model.Invitation, error) {
	inv, err := u.invitation("token_hash = ?", invitationHash(token))
	if err == nil && withState(inv).Status != model.InvitationPending {
		err = ErrNoInvitation
	}
	return inv, err
}

func (u *userService) AcceptInvitation(token string, account model.UserDBModel) (model.UserDBModel, error) {
	// RegistrationMu keeps two people from taking the same name or id.
	RegistrationMu.Lock()
	defer RegistrationMu.Unlock()
	if u.GetUserInfoByUserName(account.Username).Id > 0 {
		return account, ErrNameTaken
	}
	err := u.db.Transaction(func(tx *gorm.DB) error {
		in := &userService{db: tx}
		inv, err := in.OpenInvitation(token)
		if err != nil {
			return err
		}
		account.Role = inv.Role
		if account, err = in.insertUser(account); err != nil {
			return err
		}
		return pendingOnly(tx, inv.ID, map[string]any{"status": model.InvitationAccepted, "accepted_by": account.Id, "accepted_at": time.Now()})
	})
	if err != nil {
		return account, err
	}
	// The account exists. If its role can't be written, the other services
	// refuse it until the next change to an account or the next start.
	_ = u.SyncRoles()
	return account, nil
}

func (u *userService) invitation(query string, arg any) (inv model.Invitation, err error) {
	err = u.db.Where(query, arg).Where("status = ?", model.InvitationPending).First(&inv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrNoInvitation
	}
	return inv, err
}

func pendingOnly(db *gorm.DB, id int, changes map[string]any) error {
	result := db.Model(&model.Invitation{}).Where("id = ? AND status = ?", id, model.InvitationPending).Updates(changes)
	if result.Error == nil && result.RowsAffected == 0 {
		return ErrNoInvitation
	}
	return result.Error
}
