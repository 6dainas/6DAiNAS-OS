package service

// Token issuing (#18). Tokens keep the claim layout of CasaOS-Common's
// jwt.Claims, so every service validates them as before, and add a jti of
// "<user token version>.<session id>" (see pkg/platform/authtoken.go) so
// logout, password changes and account deletion can revoke them.

import (
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	jwtv4 "github.com/golang-jwt/jwt/v4"
)

const (
	AccessTokenTTL  = 3 * time.Hour
	RefreshTokenTTL = 7 * 24 * time.Hour
	// BrowserTokenTTL matches the refresh token: the cookie must keep media
	// and downloads working while the UI is open, and it is revoked with
	// the session.
	BrowserTokenTTL = RefreshTokenTTL
)

// SessionTokens are the tokens of one login session.
type SessionTokens struct {
	Access    string
	Refresh   string
	Browser   string
	Session   string
	ExpiresAt time.Time // of the access token
}

// NewSessionID returns a random session id.
func NewSessionID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func signToken(key *ecdsa.PrivateKey, username string, userID int, issuer, jti string, ttl time.Duration, now time.Time) (string, error) {
	claims := jwt.Claims{
		Username: username,
		ID:       userID,
		RegisteredClaims: jwtv4.RegisteredClaims{
			ExpiresAt: jwtv4.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwtv4.NewNumericDate(now),
			NotBefore: jwtv4.NewNumericDate(now),
			Issuer:    issuer,
			ID:        jti,
		},
	}
	return jwtv4.NewWithClaims(jwtv4.SigningMethodES256, claims).SignedString(key)
}

// IssueSessionTokens signs access, refresh and browser tokens for a user's
// session. An empty session starts a new one (login).
func IssueSessionTokens(key *ecdsa.PrivateKey, username string, userID int, session string) (SessionTokens, error) {
	if session == "" {
		s, err := NewSessionID()
		if err != nil {
			return SessionTokens{}, err
		}
		session = s
	}
	now := time.Now()
	jti := platform.TokenID(platform.TokenVersion(userID), session)

	t := SessionTokens{Session: session, ExpiresAt: now.Add(AccessTokenTTL)}
	var err error
	if t.Access, err = signToken(key, username, userID, platform.IssuerAccess, jti, AccessTokenTTL, now); err != nil {
		return SessionTokens{}, err
	}
	if t.Refresh, err = signToken(key, username, userID, platform.IssuerRefresh, jti, RefreshTokenTTL, now); err != nil {
		return SessionTokens{}, err
	}
	if t.Browser, err = signToken(key, username, userID, platform.IssuerBrowser, jti, BrowserTokenTTL, now); err != nil {
		return SessionTokens{}, err
	}
	return t, nil
}
