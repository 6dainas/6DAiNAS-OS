package route

// Accounts, invitations, sessions and roles for the admin pages (#122).
//
// Rules, checked here on the server:
//   - Owners and admins get in (adminsOnly in admin.go).
//   - Only an owner may change an owner's account or make someone owner.
//   - Nobody changes their own role or status, or resets their own password,
//     here. So the last owner can't lock itself out, and no one else can.
//   - An invitation is for an admin, member or guest, works once, runs out,
//     and is worth nothing once the person who made it is no longer an
//     active owner or admin.

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/random"
	v1 "github.com/IceWhaleTech/CasaOS-UserService/route/v1"
	"github.com/IceWhaleTech/CasaOS-UserService/service"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/labstack/echo/v4"
)

const (
	maxUsername       = 64
	maxInvitationNote = 80
	resetPasswordSize = 16
)

// openRoutes need no sign-in: the token of an invitation is the key.
var openRoutes = []string{"/v2/invitations/preview", "/v2/invitations/accept"}

// invitationHours are the times an invitation can be open for.
var invitationHours = map[int]bool{24: true, 7 * 24: true, 30 * 24: true}

func addAccountRoutes(e *echo.Echo) {
	e.GET("/v2/users", listAccounts)
	e.PATCH("/v2/users/:id", changeAccess)
	e.POST("/v2/users/:id/reset-password", resetPassword)
	e.DELETE("/v2/users/:id/sessions", signOutEverywhere)

	e.GET("/v2/sessions", listSessions)
	e.DELETE("/v2/sessions/:id", revokeSession)

	e.GET("/v2/roles", listRoles)

	e.GET("/v2/invitations", listInvitations)
	e.POST("/v2/invitations", createInvitation)
	e.POST("/v2/invitations/:id/renew", renewInvitation)
	e.DELETE("/v2/invitations/:id", revokeInvitation)

	tries := newRateLimit(30, time.Minute)
	e.POST("/v2/invitations/preview", previewInvitation, tries.perClient)
	e.POST("/v2/invitations/accept", acceptInvitation, tries.perClient)
}

func fail(ctx echo.Context, status int, message string) error {
	return ctx.JSON(status, map[string]string{"message": message})
}

func broken(ctx echo.Context, err error) error {
	ctx.Logger().Error(err)
	return fail(ctx, http.StatusInternalServerError, "The change could not be saved. Try again.")
}

// ── Accounts ─────────────────────────────────────────────────────────────────

type accountView struct {
	ID          int        `json:"id"`
	Username    string     `json:"username"`
	Nickname    string     `json:"nickname,omitempty"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	Sessions    int        `json:"sessions"`
	// You marks the caller's own account; CanChange says whether the caller
	// may change this one.
	You       bool `json:"you"`
	CanChange bool `json:"can_change"`
}

func listAccounts(ctx echo.Context) error {
	accounts, err := service.MyService.User().ListAccounts()
	if err != nil {
		return broken(ctx, err)
	}
	me, _ := v1.SignedInUser(ctx)
	sessions := map[int]int{}
	for _, s := range service.Sessions.List() {
		sessions[s.UserID]++
	}
	views := make([]accountView, 0, len(accounts))
	for _, a := range accounts {
		views = append(views, accountView{
			ID: a.Id, Username: a.Username, Nickname: a.Nickname, Role: a.Role, Status: a.Status,
			CreatedAt: a.CreatedAt, LastLoginAt: a.LastLoginAt, Sessions: sessions[a.Id],
			You: a.Id == me.Id, CanChange: mayChange(me, a),
		})
	}
	return ctx.JSON(http.StatusOK, map[string]any{"data": views})
}

// mayChange reports whether me may change account a.
func mayChange(me, a model2.UserDBModel) bool {
	return me.Id > 0 && me.Id != a.Id && (a.Role != platform.RoleOwner || me.Role == platform.RoleOwner)
}

// accountToChange returns the account in the path. When the caller may not
// change it, it answers the request and returns false.
func accountToChange(ctx echo.Context) (me, account model2.UserDBModel, ok bool, answer error) {
	me, signedIn := v1.SignedInUser(ctx)
	if !signedIn {
		return me, account, false, fail(ctx, http.StatusForbidden, "Only a signed-in administrator can do this.")
	}
	account = service.MyService.User().GetUserAllInfoById(ctx.Param("id"))
	switch {
	case account.Id == 0:
		return me, account, false, fail(ctx, http.StatusNotFound, "There is no such account.")
	case account.Id == me.Id:
		return me, account, false, fail(ctx, http.StatusConflict, "You can't do this to your own account.")
	case !mayChange(me, account):
		return me, account, false, fail(ctx, http.StatusForbidden, "Only an owner can change an owner's account.")
	}
	return me, account, true, nil
}

func changeAccess(ctx echo.Context) error {
	var body struct {
		Role   string `json:"role"`
		Status string `json:"status"`
	}
	if err := ctx.Bind(&body); err != nil {
		return fail(ctx, http.StatusBadRequest, "The request could not be read.")
	}
	// Two owners changing each other at the same moment must not leave the
	// NAS without one: the second sees what the first did.
	service.RegistrationMu.Lock()
	defer service.RegistrationMu.Unlock()
	me, account, ok, answer := accountToChange(ctx)
	if !ok {
		return answer
	}
	role, status := account.Role, account.Status
	var changes []string
	if body.Role != "" && body.Role != role {
		if !knownRole(body.Role) {
			return fail(ctx, http.StatusBadRequest, "There is no such role.")
		}
		if body.Role == platform.RoleOwner && me.Role != platform.RoleOwner {
			return fail(ctx, http.StatusForbidden, "Only an owner can make someone an owner.")
		}
		changes = append(changes, role+" → "+body.Role)
		role = body.Role
	}
	if body.Status != "" && body.Status != status {
		if body.Status != model2.StatusActive && body.Status != model2.StatusSuspended {
			return fail(ctx, http.StatusBadRequest, "There is no such status.")
		}
		changes = append(changes, body.Status)
		status = body.Status
	}
	if len(changes) == 0 {
		// Saved again all the same: the last try may have failed half way.
		changes = append(changes, "no change")
	}
	platform.SetAuditTarget(ctx.Request(), account.Username+" ("+strings.Join(changes, ", ")+")")
	if err := service.MyService.User().SetAccess(account.Id, role, status); err != nil {
		return broken(ctx, err)
	}
	if status == model2.StatusSuspended {
		if _, err := platform.RevokeUserTokens(account.Id); err != nil {
			return broken(ctx, err)
		}
	}
	return ctx.NoContent(http.StatusNoContent)
}

// resetPassword sets a random password, shows it once, and signs the account
// out everywhere.
func resetPassword(ctx echo.Context) error {
	_, account, ok, answer := accountToChange(ctx)
	if !ok {
		return answer
	}
	password := random.RandomString(resetPasswordSize, false)
	hash, err := encryption.HashPassword(password)
	if err != nil {
		return broken(ctx, err)
	}
	account.Password = hash
	if err := service.MyService.User().UpdateUserPassword(account); err != nil {
		return broken(ctx, err)
	}
	if _, err := platform.RevokeUserTokens(account.Id); err != nil {
		return broken(ctx, err)
	}
	return ctx.JSON(http.StatusOK, map[string]any{"data": map[string]string{"username": account.Username, "password": password}})
}

// ── Sessions ─────────────────────────────────────────────────────────────────

type sessionView struct {
	service.Session
	Username  string `json:"username"`
	Current   bool   `json:"current"` // the one that asks
	CanRevoke bool   `json:"can_revoke"`
}

func mayRevoke(me, a model2.UserDBModel) bool {
	return me.Id > 0 && (me.Id == a.Id || mayChange(me, a))
}

func listSessions(ctx echo.Context) error {
	accounts, err := service.MyService.User().ListAccounts()
	if err != nil {
		return broken(ctx, err)
	}
	byID := map[int]model2.UserDBModel{}
	for _, a := range accounts {
		byID[a.Id] = a
	}
	me, _ := v1.SignedInUser(ctx)
	current := v1.SessionID(ctx)
	views := []sessionView{}
	for _, s := range service.Sessions.List() {
		a, ok := byID[s.UserID]
		if !ok {
			continue
		}
		views = append(views, sessionView{Session: s, Username: a.Username, Current: s.ID == current, CanRevoke: s.ID != current && mayRevoke(me, a)})
	}
	return ctx.JSON(http.StatusOK, map[string]any{"data": views})
}

func revokeSession(ctx echo.Context) error {
	s, ok := service.Sessions.Get(ctx.Param("id"))
	if !ok {
		return fail(ctx, http.StatusNotFound, "This session has already ended.")
	}
	account := service.MyService.User().GetUserInfoById(strconv.Itoa(s.UserID))
	platform.SetAuditTarget(ctx.Request(), account.Username)
	if me, signedIn := v1.SignedInUser(ctx); !signedIn || !mayRevoke(me, account) {
		return fail(ctx, http.StatusForbidden, "Only an owner can sign an owner out.")
	}
	if err := platform.RevokeSession(s.ID, time.Now().Add(service.RefreshTokenTTL)); err != nil {
		return broken(ctx, err)
	}
	service.Sessions.Ended(s.ID)
	return ctx.NoContent(http.StatusNoContent)
}

func signOutEverywhere(ctx echo.Context) error {
	_, account, ok, answer := accountToChange(ctx)
	if !ok {
		return answer
	}
	if _, err := platform.RevokeUserTokens(account.Id); err != nil {
		return broken(ctx, err)
	}
	return ctx.NoContent(http.StatusNoContent)
}

// ── Roles ────────────────────────────────────────────────────────────────────

type roleView struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	About string   `json:"about"`
	Can   []string `json:"can"` // ids of roleAreas
}

// What the roles can do. It describes platform.Authorize and the rules in
// this file; it does not set them.
var (
	roleAreas = []map[string]string{
		{"id": "dashboard", "name": "See the dashboard"},
		{"id": "apps.open", "name": "Open installed apps"},
		{"id": "profile", "name": "Change their own profile, password and look"},
		{"id": "files", "name": "Files and shared folders"},
		{"id": "apps.manage", "name": "Install, update and remove apps"},
		{"id": "system", "name": "Storage, network, security and system settings"},
		{"id": "users", "name": "Users, invitations and sessions"},
		{"id": "audit", "name": "Audit log"},
		{"id": "owners", "name": "Make or change owners"},
	}
	roleList = []roleView{
		{platform.RoleOwner, "Owner", "Runs the NAS. There is always at least one.",
			[]string{"dashboard", "apps.open", "profile", "files", "apps.manage", "system", "users", "audit", "owners"}},
		{platform.RoleAdmin, "Admin", "Manages everything except owners.",
			[]string{"dashboard", "apps.open", "profile", "files", "apps.manage", "system", "users", "audit"}},
		{platform.RoleMember, "Member", "Sees the dashboard and opens apps.",
			[]string{"dashboard", "apps.open", "profile"}},
		{platform.RoleGuest, "Guest", "Today the same as a member.",
			[]string{"dashboard", "apps.open", "profile"}},
	}
)

func knownRole(id string) bool {
	for _, r := range roleList {
		if r.ID == id {
			return true
		}
	}
	return false
}

func listRoles(ctx echo.Context) error {
	return ctx.JSON(http.StatusOK, map[string]any{"data": roleList, "areas": roleAreas})
}

// ── Invitations ──────────────────────────────────────────────────────────────

const invitationOver = "This invitation no longer works. Ask for a new one."

// newLinks limits how many links one admin makes.
var newLinks = newRateLimit(20, time.Hour)

func listInvitations(ctx echo.Context) error {
	list, err := service.MyService.User().ListInvitations()
	if err != nil {
		return broken(ctx, err)
	}
	return ctx.JSON(http.StatusOK, map[string]any{"data": list})
}

func createInvitation(ctx echo.Context) error {
	var body struct {
		Role  string `json:"role"`
		Note  string `json:"note"`
		Hours int    `json:"hours"`
	}
	if err := ctx.Bind(&body); err != nil {
		return fail(ctx, http.StatusBadRequest, "The request could not be read.")
	}
	me, ok := v1.SignedInUser(ctx)
	if !ok {
		return fail(ctx, http.StatusForbidden, "Only a signed-in administrator can do this.")
	}
	body.Note = strings.TrimSpace(body.Note)
	switch {
	case !knownRole(body.Role) || body.Role == platform.RoleOwner:
		return fail(ctx, http.StatusBadRequest, "An invitation is for an admin, a member or a guest.")
	case !invitationHours[body.Hours]:
		return fail(ctx, http.StatusBadRequest, "An invitation is open for 24 hours, 7 days or 30 days.")
	case len(body.Note) > maxInvitationNote || hasControl(body.Note):
		return fail(ctx, http.StatusBadRequest, fmt.Sprintf("Use at most %d characters to say who it is for.", maxInvitationNote))
	}
	platform.SetAuditTarget(ctx.Request(), strings.TrimSpace(body.Note+" as "+body.Role))
	if !newLinks.allow(strconv.Itoa(me.Id)) {
		return fail(ctx, http.StatusTooManyRequests, "That is a lot of invitations. Try again in an hour.")
	}
	inv, token, err := service.MyService.User().CreateInvitation(model2.Invitation{
		Role: body.Role, Note: body.Note, TTLHours: body.Hours, CreatedBy: me.Id,
	})
	if err != nil {
		return broken(ctx, err)
	}
	return ctx.JSON(http.StatusCreated, map[string]any{"data": inv, "token": token})
}

// renewInvitation makes a new link, for an invitation that ran out or whose
// link was lost. The old link stops working.
func renewInvitation(ctx echo.Context) error {
	me, ok := v1.SignedInUser(ctx)
	if !ok {
		return fail(ctx, http.StatusForbidden, "Only a signed-in administrator can do this.")
	}
	if !newLinks.allow(strconv.Itoa(me.Id)) {
		return fail(ctx, http.StatusTooManyRequests, "That is a lot of invitations. Try again in an hour.")
	}
	id, _ := strconv.Atoi(ctx.Param("id"))
	inv, token, err := service.MyService.User().RenewInvitation(id, me.Id)
	if errors.Is(err, service.ErrNoInvitation) {
		return fail(ctx, http.StatusNotFound, "This invitation was used or revoked.")
	}
	if err != nil {
		return broken(ctx, err)
	}
	platform.SetAuditTarget(ctx.Request(), strings.TrimSpace(inv.Note+" as "+inv.Role))
	return ctx.JSON(http.StatusOK, map[string]any{"data": inv, "token": token})
}

func revokeInvitation(ctx echo.Context) error {
	id, _ := strconv.Atoi(ctx.Param("id"))
	inv, err := service.MyService.User().RevokeInvitation(id)
	if errors.Is(err, service.ErrNoInvitation) {
		return fail(ctx, http.StatusNotFound, "This invitation was used or revoked.")
	}
	if err != nil {
		return broken(ctx, err)
	}
	platform.SetAuditTarget(ctx.Request(), strings.TrimSpace(inv.Note+" as "+inv.Role))
	return ctx.NoContent(http.StatusNoContent)
}

// openInvitation returns the invitation of a token and who made it. One made
// by someone who may no longer invite people is not open.
func openInvitation(token string) (model2.Invitation, model2.UserDBModel, error) {
	inv, err := service.MyService.User().OpenInvitation(token)
	if err != nil {
		return inv, model2.UserDBModel{}, err
	}
	by := service.MyService.User().GetUserInfoById(strconv.Itoa(inv.CreatedBy))
	if by.Id == 0 || by.Status == model2.StatusSuspended || !platform.IsAdminRole(by.Role) {
		return inv, by, service.ErrNoInvitation
	}
	return inv, by, nil
}

func previewInvitation(ctx echo.Context) error {
	// The token is in the body, so it stays out of logs and history.
	var body struct {
		Token string `json:"token"`
	}
	_ = ctx.Bind(&body)
	inv, by, err := openInvitation(body.Token)
	if errors.Is(err, service.ErrNoInvitation) {
		return fail(ctx, http.StatusNotFound, invitationOver)
	}
	if err != nil {
		return broken(ctx, err)
	}
	name := by.Nickname
	if name == "" {
		name = by.Username
	}
	return ctx.JSON(http.StatusOK, map[string]any{"data": map[string]any{"role": inv.Role, "invited_by": name, "expires_at": inv.ExpiresAt}})
}

func acceptInvitation(ctx echo.Context) error {
	var body struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	_ = ctx.Bind(&body)
	_, _, err := openInvitation(body.Token)
	if errors.Is(err, service.ErrNoInvitation) {
		return fail(ctx, http.StatusNotFound, invitationOver)
	}
	if err != nil {
		return broken(ctx, err)
	}
	name := body.Username
	if name == "" || len(name) > maxUsername || name != strings.TrimSpace(name) || hasControl(name) {
		return fail(ctx, http.StatusBadRequest, fmt.Sprintf("Choose a username of at most %d characters.", maxUsername))
	}
	if len(body.Password) < encryption.MinPasswordLength {
		return fail(ctx, http.StatusBadRequest, fmt.Sprintf("Use a password with at least %d characters.", encryption.MinPasswordLength))
	}
	hash, err := encryption.HashPassword(body.Password)
	if err != nil {
		return broken(ctx, err)
	}
	account, err := service.MyService.User().AcceptInvitation(body.Token, model2.UserDBModel{Username: name, Password: hash, Status: model2.StatusActive})
	switch {
	case errors.Is(err, service.ErrNameTaken):
		return fail(ctx, http.StatusConflict, "That username is already taken.")
	case errors.Is(err, service.ErrNoInvitation):
		return fail(ctx, http.StatusNotFound, invitationOver)
	case err != nil:
		return broken(ctx, err)
	}
	platform.SetAuditTarget(ctx.Request(), account.Username)
	// Where the account's settings and avatar go.
	if err := os.MkdirAll(filepath.Join(config.AppInfo.UserDataPath, strconv.Itoa(account.Id)), 0o750); err != nil {
		ctx.Logger().Error(err)
	}
	return ctx.JSON(http.StatusCreated, map[string]any{"data": map[string]string{"username": account.Username, "role": account.Role}})
}

func hasControl(s string) bool { return strings.IndexFunc(s, unicode.IsControl) >= 0 }

// ── Rate limit ───────────────────────────────────────────────────────────────

// rateLimit allows each key max times per window.
type rateLimit struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	counts map[string]int
	resets time.Time
}

func newRateLimit(max int, window time.Duration) *rateLimit {
	return &rateLimit{max: max, window: window, counts: map[string]int{}}
}

// allow counts one use. All counts start again together when the window ends,
// so the table never holds more than one window's keys.
func (l *rateLimit) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); now.After(l.resets) {
		l.counts, l.resets = map[string]int{}, now.Add(l.window)
	}
	if l.counts[key] >= l.max {
		return false
	}
	l.counts[key]++
	return true
}

func (l *rateLimit) perClient(next echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx echo.Context) error {
		if !l.allow(ctx.RealIP()) {
			return fail(ctx, http.StatusTooManyRequests, "Too many tries. Wait a minute and try again.")
		}
		return next(ctx)
	}
}
