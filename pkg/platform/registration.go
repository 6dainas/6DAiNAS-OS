package platform

// Registration with the gateway and the message bus (#34).
//
// Services used to register their gateway routes and message-bus event types
// once at startup, trying at most 10 times over 10 seconds and then giving up
// or panicking. If the gateway or the bus started late, or restarted later
// (on a new random port), routes and event types stayed missing until every
// service was restarted by hand. KeepRegistered retries with backoff for as
// long as the service runs and registers again whenever the other service's
// address changes.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// Backoff is an exponential backoff: the first retry waits Initial, each
// later one twice as long, up to Max.
type Backoff struct {
	Initial time.Duration
	Max     time.Duration
}

// RegistrationBackoff is used to retry registrations: 1 s, 2 s, 4 s ... 30 s.
var RegistrationBackoff = Backoff{Initial: time.Second, Max: 30 * time.Second}

// AddressWatchInterval is how often KeepRegistered checks whether the
// service it registered with now publishes a different address.
var AddressWatchInterval = 5 * time.Second

// RegistrationLogger receives KeepRegistered's progress messages. Services
// point it at their own logger; the default writes to the standard logger.
var RegistrationLogger = func(msg string, err error) {
	if err != nil {
		log.Printf("%s: %v", msg, err)
		return
	}
	log.Print(msg)
}

// Retry calls attempt until it returns nil or ctx ends, waiting between
// failures according to b. onFailure, if not nil, is called after every
// failure with the attempt number, the error and the wait before the next
// try. Retry returns nil on success or ctx.Err() when cancelled.
func Retry(ctx context.Context, b Backoff, attempt func(ctx context.Context) error, onFailure func(n int, err error, wait time.Duration)) error {
	wait := b.Initial
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := attempt(ctx)
		if err == nil {
			return nil
		}
		if onFailure != nil {
			onFailure(n, err, wait)
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
		if wait *= 2; wait > b.Max {
			wait = b.Max
		}
	}
}

// ErrAddressNotPublished means a service hasn't written its address file yet.
var ErrAddressNotPublished = errors.New("address not published yet")

// ReadAddress returns the address a service published in addressFile, such
// as "http://127.0.0.1:41234".
func ReadAddress(addressFile string) (string, error) {
	b, err := os.ReadFile(addressFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%s: %w", addressFile, ErrAddressNotPublished)
		}
		return "", err
	}
	addr := strings.TrimSpace(string(b))
	if addr == "" {
		return "", fmt.Errorf("%s is empty: %w", addressFile, ErrAddressNotPublished)
	}
	return addr, nil
}

// KeepRegistered keeps this service registered with another service whose
// address is published in addressFile. It calls register with that address,
// retrying with RegistrationBackoff until it succeeds, and calls it again
// whenever the published address changes (the other service restarted). It
// returns when ctx ends; run it in its own goroutine. register must be
// idempotent.
func KeepRegistered(ctx context.Context, what, addressFile string, register func(ctx context.Context, address string) error) {
	keepRegistered(ctx, RegistrationBackoff, AddressWatchInterval, RegistrationLogger, what, addressFile, register)
}

func keepRegistered(ctx context.Context, b Backoff, watch time.Duration, logf func(string, error), what, addressFile string, register func(ctx context.Context, address string) error) {
	registered := ""
	for {
		current, _ := ReadAddress(addressFile)
		if registered == "" || (current != "" && current != registered) {
			if registered != "" {
				logf(fmt.Sprintf("%s: address changed from %s to %s, registering again", what, registered, current), nil)
			}
			err := Retry(ctx, b, func(ctx context.Context) error {
				addr, err := ReadAddress(addressFile)
				if err != nil {
					return err
				}
				if err := register(ctx, addr); err != nil {
					return err
				}
				registered = addr
				return nil
			}, func(n int, err error, wait time.Duration) {
				logf(fmt.Sprintf("%s: attempt %d failed, retrying in %s", what, n, wait), err)
			})
			if err != nil {
				return // ctx ended
			}
			logf(fmt.Sprintf("%s: registered with %s", what, registered), nil)
		}

		t := time.NewTimer(watch)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// gatewayRoutesAPI is the gateway management endpoint for adding a route.
const gatewayRoutesAPI = "/v1/gateway/routes"

var registrationClient = &http.Client{Timeout: 10 * time.Second}

// RegisterGatewayRoutes asks the gateway, at its management address, to
// proxy each of paths to target. Registering an existing route again just
// replaces it. Requests go through http.DefaultTransport, so they carry the
// service token once InstallServiceTokenTransport has been called.
func RegisterGatewayRoutes(ctx context.Context, managementAddress, target string, paths ...string) error {
	url := strings.TrimSuffix(managementAddress, "/") + gatewayRoutesAPI
	for _, p := range paths {
		body, err := json.Marshal(map[string]string{"path": p, "target": target})
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := registrationClient.Do(req)
		if err != nil {
			return fmt.Errorf("register route %s: %w", p, err)
		}
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			return fmt.Errorf("register route %s: gateway answered %s: %s", p, resp.Status, strings.TrimSpace(string(msg)))
		}
	}
	return nil
}
