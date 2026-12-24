package samba

import (
	"net"
	"os"
	"testing"

	"github.com/hirochachacha/go-smb2"
	"github.com/stretchr/testify/assert"
)

func TestIsUnreachable(t *testing.T) {
	_, err := GetSambaSharesList("127.0.0.1", "1", "user", "password")
	assert.True(t, IsUnreachable(err), "nothing is listening: %v", err)
	_, err = GetSambaSharesList("nas.invalid", "445", "user", "password")
	assert.True(t, IsUnreachable(err), "name not resolved: %v", err)

	// accepts connections, but closes them without answering, as a host that is starting
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	assert.NoError(t, err)
	_, err = GetSambaSharesList(host, port, "user", "password")
	assert.True(t, IsUnreachable(err), "connection closed: %v", err)

	assert.False(t, IsUnreachable(nil))
	assert.False(t, IsUnreachable(os.ErrPermission))
	_, err = os.ReadDir("/does/not/exist")
	assert.False(t, IsUnreachable(err), "file system error: %v", err)
	assert.False(t, IsUnreachable(&smb2.ResponseError{Code: 0xC000006D})) // STATUS_LOGON_FAILURE
}
