// This file verifies X-Ray UDP test daemon port allocation, segment capture,
// message counting, and backward-compatible ReadUDP execution.
package xraytest

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"goa.design/goa/v3/middleware/xray"
)

// TestDaemonReadAndExtractSegment verifies that NewDaemon binds a free
// localhost UDP port and captures emitted X-Ray segments without port races,
// even when the code under test is slow to send them.
func TestDaemonReadAndExtractSegment(t *testing.T) {
	daemon := NewDaemon(t)
	conn, err := net.Dial("udp", daemon.Addr)
	require.NoError(t, err)
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Errorf("close connection: %v", closeErr)
		}
	}()

	seg := xray.NewSegment("svc", xray.NewTraceID(), xray.NewID(), conn)
	messages := daemon.Read(t, 1, func() {
		// A 100ms deadline that starts before the sender would expire here.
		time.Sleep(150 * time.Millisecond)
		seg.Close()
	})
	require.Len(t, messages, 1)
	decoded := ExtractSegment(t, messages[0])
	assert.Equal(t, "svc", decoded.Name)
	assert.False(t, decoded.InProgress)
}

// TestReceiveRejectsExtraMessages verifies that one message more than expected
// is an error that shows every message.
func TestReceiveRejectsExtraMessages(t *testing.T) {
	cases := map[string]struct {
		expected int
		sent     []string
		err      string
	}{
		"none expected": {0, []string{"a"}, "expected 0 messages, got 1. All messages:\na"},
		"one expected":  {1, []string{"a", "b"}, "expected 1 messages, got 2. All messages:\na\nb"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			daemon := NewDaemon(t)
			conn, err := net.Dial("udp", daemon.Addr)
			require.NoError(t, err)
			for _, message := range c.sent {
				_, err := conn.Write([]byte(message))
				require.NoError(t, err)
			}
			require.NoError(t, conn.Close())
			_, err = receive(daemon.listener, c.expected)
			require.EqualError(t, err, c.err)
		})
	}
}

// TestReadUDPDeprecatedZeroMessages verifies that deprecated ReadUDP remains
// functional on an ephemeral localhost address.
func TestReadUDPDeprecatedZeroMessages(t *testing.T) {
	messages := ReadUDP(t, "127.0.0.1:0", 0, func() {})
	assert.Empty(t, messages)
}
