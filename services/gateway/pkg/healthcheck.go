package pkg

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	http2 "github.com/IceWhaleTech/CasaOS-Common/utils/http"
)

var ErrCheckURLNotOK = errors.New("check url did not return 200 OK")

// CheckURL returns nil only when url answers 200 OK within timeout.
func CheckURL(url string, timeout time.Duration) error {
	response, err := http2.Get(url, timeout)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: got %d", ErrCheckURLNotOK, response.StatusCode)
	}

	return nil
}

// CheckURLWithRetry calls CheckURL up to retry+1 times, waiting interval
// between failed attempts, and returns the last error. onAttempt, if not
// nil, is called before each attempt with the number of retries left.
func CheckURLWithRetry(url string, retry uint, interval, timeout time.Duration, onAttempt func(retriesLeft uint)) error {
	var err error
	for attempt := uint(0); attempt <= retry; attempt++ {
		if onAttempt != nil {
			onAttempt(retry - attempt)
		}
		if err = CheckURL(url, timeout); err == nil {
			return nil
		}
		if attempt < retry {
			time.Sleep(interval)
		}
	}
	return err
}
