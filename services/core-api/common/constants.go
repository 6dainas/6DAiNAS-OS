package common

const (
	SERVICENAME = "casaos"
	BODY        = " "
	RANW_NAME   = "IceWhale-RemoteAccess"
)

// VERSION is replaced by the release build when a tagged artifact is created.
var VERSION = "0.6.0-beta.10"

// ReleaseSigningPublicKey is the base64 DER Ed25519 key that signs release
// checksums.txt files (#12). scripts/release/build-binaries.sh sets it from
// installer/release-signing.pub. Empty means no key is configured yet: the
// in-app update then checks checksums but not signatures.
var ReleaseSigningPublicKey = ""
