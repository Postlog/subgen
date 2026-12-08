package netproxy_test

import (
	"context"
	"io"
	"net"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/netproxy"
)

func startTCPMock(t *testing.T, handle func(net.Conn)) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			go func() {
				defer func() { _ = conn.Close() }()

				if handle != nil {
					handle(conn)
				}
			}()
		}
	}()

	return ln.Addr().String()
}

func TestProbe_SOCKS5NoAuth(t *testing.T) {
	t.Parallel()

	addr := startTCPMock(t, func(c net.Conn) {
		var hdr [3]byte
		if _, err := io.ReadFull(c, hdr[:]); err != nil {
			return
		}

		_, _ = c.Write([]byte{0x05, 0x00})
	})

	d, err := netproxy.Probe(context.Background(), "socks5://"+addr)
	require.NoError(t, err)
	require.GreaterOrEqual(t, d.Nanoseconds(), int64(0))
}

func TestProbe_SOCKS5UserPass(t *testing.T) {
	t.Parallel()

	addr := startTCPMock(t, func(c net.Conn) {
		var hdr [4]byte
		if _, err := io.ReadFull(c, hdr[:]); err != nil {
			return
		}

		_, _ = c.Write([]byte{0x05, 0x02})

		var authHdr [2]byte
		if _, err := io.ReadFull(c, authHdr[:]); err != nil {
			return
		}

		u := make([]byte, authHdr[1])
		if _, err := io.ReadFull(c, u); err != nil {
			return
		}

		var pLen [1]byte
		if _, err := io.ReadFull(c, pLen[:]); err != nil {
			return
		}

		p := make([]byte, pLen[0])
		if _, err := io.ReadFull(c, p); err != nil {
			return
		}

		if string(u) == "alice" && string(p) == "secret" {
			_, _ = c.Write([]byte{0x01, 0x00})
		} else {
			_, _ = c.Write([]byte{0x01, 0x01})
		}
	})

	_, err := netproxy.Probe(context.Background(), "socks5://alice:secret@"+addr)
	require.NoError(t, err)

	_, err = netproxy.Probe(context.Background(), "socks5://alice:wrong@"+addr)
	require.ErrorContains(t, err, "authentication failed")
}

func TestProbe_SOCKS5InvalidResponse(t *testing.T) {
	t.Parallel()

	addr := startTCPMock(t, func(c net.Conn) {
		var buf [3]byte

		_, _ = io.ReadFull(c, buf[:])
		_, _ = c.Write([]byte("HT"))
	})

	_, err := netproxy.Probe(context.Background(), "socks5://"+addr)
	require.ErrorContains(t, err, "unexpected SOCKS version")
}

func TestProbe_HTTPAndErrors(t *testing.T) {
	t.Parallel()

	addr := startTCPMock(t, nil)

	_, err := netproxy.Probe(context.Background(), "http://"+addr)
	require.NoError(t, err)

	_, err = netproxy.Probe(context.Background(), "ftp://127.0.0.1:21")
	require.Error(t, err)
}
