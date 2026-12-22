// Package testutil provides shared test helpers.
package testutil

import (
	"net"
	"testing"
)

// FreePort listens on addr with port 0 and closes the listener before
// returning the assigned TCP port. The port is not reserved.
func FreePort(t *testing.T, addr string) string {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}
