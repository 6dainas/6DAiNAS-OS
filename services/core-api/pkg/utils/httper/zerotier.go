package httper

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"strings"
	"time"
)

// ztClient talks to the local ZeroTier daemon. The timeout keeps a stuck
// daemon from hanging the calling request handler forever.
var ztClient = &http.Client{Timeout: 30 * time.Second}

func ZTGet(url string) ([]byte, error) {
	port, err := ioutil.ReadFile("/var/lib/zerotier-one/zerotier-one.port")
	if err != nil {
		return nil, err
	}

	// Build the target URL
	targetURL := fmt.Sprintf("http://localhost:%s%s", strings.TrimSpace(string(port)), url)

	// Create a new request
	req, err := http.NewRequest("GET", targetURL, nil)
	if err != nil {
		return nil, err
	}

	// Add the X-ZT1-AUTH header
	authToken, err := ioutil.ReadFile("/var/lib/zerotier-one/authtoken.secret")
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-ZT1-AUTH", strings.TrimSpace(string(authToken)))

	resp, err := ztClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return respBody, nil
}
func ZTPost(url string, body string) ([]byte, error) {
	port, err := ioutil.ReadFile("/var/lib/zerotier-one/zerotier-one.port")
	if err != nil {
		return nil, err
	}
	// Build the target URL
	targetURL := fmt.Sprintf("http://localhost:%s%s", strings.TrimSpace(string(port)), url)

	// Create a new request
	req, err := http.NewRequest("POST", targetURL, strings.NewReader(body))
	if err != nil {
		return nil, err
	}

	// Add the X-ZT1-AUTH header
	authToken, err := ioutil.ReadFile("/var/lib/zerotier-one/authtoken.secret")
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-ZT1-AUTH", strings.TrimSpace(string(authToken)))

	resp, err := ztClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return respBody, nil
}
