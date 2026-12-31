package base

import (
	"net/url"
	"strings"
)

// OAuthRelayURL is the address registered as the redirect URI of this
// project's own Google, Microsoft and Dropbox OAuth apps. The relay sends the
// browser on to the NAS address in the state parameter. It sees every sign-in
// code, so there is deliberately no default: builds used to fall back to
// IceWhale's relay (#21). Set at build time, see
// scripts/release/build-binaries.sh.
var OAuthRelayURL = ""

// OAuthConfigured reports whether this build can run a cloud drive sign-in:
// it has the provider's app credentials and an https relay.
func OAuthConfigured(clientID, clientSecret string) bool {
	relay, err := url.Parse(OAuthRelayURL)
	return err == nil && relay.Scheme == "https" && relay.Host != "" &&
		strings.TrimSpace(clientID) != "" && strings.TrimSpace(clientSecret) != ""
}
