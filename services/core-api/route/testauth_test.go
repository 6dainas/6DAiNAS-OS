package route

import (
	"crypto/ecdsa"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/external"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
)

var (
	testKeyOnce sync.Once
	testKey     *ecdsa.PrivateKey
	testKeyErr  error
)

// testSigningKey makes core-api trust a fresh key pair, served as the user
// service's JWKS, and returns the private key to sign test tokens with.
func testSigningKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	testKeyOnce.Do(func() {
		priv, pub, err := jwt.GenerateKeyPair()
		if err != nil {
			testKeyErr = err
			return
		}
		jwks, err := jwt.GenerateJwksJSON(pub)
		if err != nil {
			testKeyErr = err
			return
		}
		server := httptest.NewServer(jwt.JWKSHandler(jwks)) // lives as long as the test binary
		dir, err := os.MkdirTemp("", "core-api-runtime-")
		if err != nil {
			testKeyErr = err
			return
		}
		if err := os.WriteFile(filepath.Join(dir, external.UserServiceAddressFilename), []byte(server.URL), 0o600); err != nil {
			testKeyErr = err
			return
		}
		config.CommonInfo.RuntimePath = dir
		testKey = priv
	})
	if testKeyErr != nil {
		t.Fatal(testKeyErr)
	}
	return testKey
}
