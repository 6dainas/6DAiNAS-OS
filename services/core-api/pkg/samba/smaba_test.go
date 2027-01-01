package samba

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/cloudsoda/go-smb2"
)

func TestExplanationTellsAWrongPasswordFromAnUnreachableComputer(t *testing.T) {
	refused := explain(&smb2.ResponseError{Code: 0xC000006D})
	if !errors.Is(refused, ErrSignIn) || Explanation(refused) != ErrSignIn.Error() {
		t.Errorf("logon failure explained as %v", refused)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	listener.Close()
	_, err = GetSambaSharesList("127.0.0.1", port, "bob", "pw")
	if !errors.Is(err, ErrUnreachable) {
		t.Errorf("closed port explained as %v", err)
	}

	if got := Explanation(errors.New("secret detail")); strings.Contains(got, "secret") {
		t.Errorf("technical detail shown: %q", got)
	}
}
