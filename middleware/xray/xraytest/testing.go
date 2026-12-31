// Package xraytest contains test helpers for package xray that are used by
// transport-specific X-Ray middleware tests.
package xraytest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"goa.design/goa/v3/middleware/xray"
)

type (
	// Daemon owns a bound localhost UDP listener on an OS-assigned free port for
	// one X-Ray test or subtest. Keeping the socket bound across client dialing
	// and segment reads avoids port collisions and Windows reserved-port errors.
	Daemon struct {
		// Addr is the bound "127.0.0.1:<port>" address that X-Ray clients dial.
		Addr string
		// listener is the bound UDP socket receiving emitted X-Ray datagrams.
		listener *net.UDPConn
	}
)

const (
	// endOfMessages is the datagram that marks the end of what sender sent. It
	// is not a valid X-Ray datagram.
	endOfMessages = "xraytest: end of messages"
	// receiveTimeout bounds the wait for a datagram that was never sent. Only a
	// failing test waits this long.
	receiveTimeout = 10 * time.Second
)

// NewDaemon binds a UDP listener on 127.0.0.1:0 and closes it when t finishes.
func NewDaemon(t *testing.T) *Daemon {
	t.Helper()
	listener, err := net.ListenUDP("udp", &net.UDPAddr{
		IP:   net.IPv4(127, 0, 0, 1),
		Port: 0,
	})
	if err != nil {
		t.Fatalf("listen UDP on free port: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := listener.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
			t.Errorf("close UDP test daemon: %v", closeErr)
		}
	})
	return &Daemon{
		Addr:     listener.LocalAddr().String(),
		listener: listener,
	}
}

// ReadUDP runs sender and verifies that exactly expectedMessages UDP datagrams
// arrive on udplisten. sender must send them all before it returns.
//
// Deprecated: Use NewDaemon and (*Daemon).Read so the OS assigns an unreserved
// port and keeps the socket bound for the duration of the test.
func ReadUDP(t *testing.T, udplisten string, expectedMessages int, sender func()) []string {
	t.Helper()
	resAddr, err := net.ResolveUDPAddr("udp", udplisten)
	if err != nil {
		t.Fatal(err)
	}
	var listener *net.UDPConn
	for range 5 {
		listener, err = net.ListenUDP("udp", resAddr)
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if listener == nil || err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := listener.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
			t.Errorf("close UDP listener: %v", closeErr)
		}
	}()
	return readUDPConn(t, listener, expectedMessages, sender)
}

// ExtractSegment returns the unmarshalled segment JSON from an X-Ray UDP datagram.
func ExtractSegment(t *testing.T, js string) *xray.Segment {
	t.Helper()

	var s *xray.Segment
	elems := strings.Split(js, "\n")
	if len(elems) != 2 {
		t.Fatalf("invalid number of lines, expected 2 got %d: %v", len(elems), elems)
	}
	if elems[0] != xray.UDPHeader[:len(xray.UDPHeader)-1] {
		t.Errorf("invalid header, got %s", elems[0])
	}
	err := json.Unmarshal([]byte(elems[1]), &s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Read runs sender and verifies that exactly expectedMessages UDP datagrams
// arrive on d. sender must send them all before it returns.
func (d *Daemon) Read(t *testing.T, expectedMessages int, sender func()) []string {
	t.Helper()
	return readUDPConn(t, d.listener, expectedMessages, sender)
}

// readUDPConn runs sender and returns the datagrams it sent to listener. It
// fails t unless there are exactly expectedMessages of them.
func readUDPConn(t *testing.T, listener *net.UDPConn, expectedMessages int, sender func()) []string {
	t.Helper()
	sender()
	messages, err := receive(listener, expectedMessages)
	if err != nil {
		t.Fatal(err)
	}
	return messages
}

// receive returns the datagrams already sent to listener. It sends
// endOfMessages after them, so it needs no quiet period to know that nothing
// else is coming. It keeps reading after that marker while messages are
// missing, because UDP does not promise order.
func receive(listener *net.UDPConn, expectedMessages int) (messages []string, err error) {
	marker, err := net.Dial("udp", listener.LocalAddr().String())
	if err != nil {
		return nil, fmt.Errorf("dial UDP listener: %w", err)
	}
	defer func() {
		err = errors.Join(err, marker.Close())
	}()
	if _, err := marker.Write([]byte(endOfMessages)); err != nil {
		return nil, fmt.Errorf("mark end of messages: %w", err)
	}
	if err := listener.SetReadDeadline(time.Now().Add(receiveTimeout)); err != nil {
		return nil, fmt.Errorf("set UDP read deadline: %w", err)
	}
	msg := make([]byte, 1024*32)
	for ended := false; !ended || len(messages) < expectedMessages; {
		n, _, err := listener.ReadFrom(msg)
		if err != nil {
			return nil, fmt.Errorf("expected %d messages, got %d: %w. All messages:\n%s",
				expectedMessages, len(messages), err, strings.Join(messages, "\n"))
		}
		if string(msg[:n]) == endOfMessages {
			ended = true
			continue
		}
		messages = append(messages, string(msg[:n]))
	}
	if len(messages) > expectedMessages {
		return nil, fmt.Errorf("expected %d messages, got %d. All messages:\n%s",
			expectedMessages, len(messages), strings.Join(messages, "\n"))
	}
	return messages, nil
}
