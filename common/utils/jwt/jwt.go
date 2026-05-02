package jwt

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"time"

	gojwt "github.com/golang-jwt/jwt"
)

const JWKSPath = ".well-known/jwks.json"

// Claims holds the standard JWT claims plus service-specific fields.
type Claims struct {
	gojwt.StandardClaims
	ID       int    `json:"id"`
	Username string `json:"username"`
}

// GenerateKeyPair generates a new ECDSA P-256 key pair.
func GenerateKeyPair() (*ecdsa.PrivateKey, *ecdsa.PublicKey, error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	return privateKey, &privateKey.PublicKey, nil
}

// GetAccessToken creates a signed JWT access token for the given user.
func GetAccessToken(username string, privateKey *ecdsa.PrivateKey, userID int) (string, error) {
	claims := Claims{
		StandardClaims: gojwt.StandardClaims{
			ExpiresAt: time.Now().Add(1 * time.Hour).Unix(),
			IssuedAt:  time.Now().Unix(),
		},
		ID:       userID,
		Username: username,
	}
	token := gojwt.NewWithClaims(gojwt.SigningMethodES256, claims)
	return token.SignedString(privateKey)
}

// GetRefreshToken creates a signed JWT refresh token (longer expiry).
func GetRefreshToken(username string, privateKey *ecdsa.PrivateKey, userID int) (string, error) {
	claims := Claims{
		StandardClaims: gojwt.StandardClaims{
			ExpiresAt: time.Now().Add(30 * 24 * time.Hour).Unix(),
			IssuedAt:  time.Now().Unix(),
		},
		ID:       userID,
		Username: username,
	}
	token := gojwt.NewWithClaims(gojwt.SigningMethodES256, claims)
	return token.SignedString(privateKey)
}

// Validate verifies a token string and returns the claims.
func Validate(tokenStr string, getPublicKey func() (*ecdsa.PublicKey, error)) (bool, *Claims, error) {
	claims := &Claims{}
	token, err := gojwt.ParseWithClaims(tokenStr, claims, func(t *gojwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*gojwt.SigningMethodECDSA); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return getPublicKey()
	})
	if err != nil {
		return false, nil, err
	}
	return token.Valid, claims, nil
}

// ParseToken parses a JWT and returns the claims without validating the signature.
func ParseToken(tokenStr string, getPublicKey func() (*ecdsa.PublicKey, error)) (*Claims, error) {
	valid, claims, err := Validate(tokenStr, getPublicKey)
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, errors.New("token is not valid")
	}
	return claims, nil
}

// JWKSHandler returns an http.Handler that serves the pre-generated JWKS JSON.
// Pass the output of GenerateJwksJSON as jwksJSON.
func JWKSHandler(jwksJSON []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(jwksJSON)
	})
}

// GenerateJwksJSON serialises the public key as a JWKS JSON document.
func GenerateJwksJSON(publicKey *ecdsa.PublicKey) ([]byte, error) {
	derBytes, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return nil, err
	}
	pemBlock := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: derBytes})
	return json.Marshal(map[string]interface{}{
		"keys": []map[string]interface{}{
			{"kty": "EC", "use": "sig", "pem": string(pemBlock)},
		},
	})
}
