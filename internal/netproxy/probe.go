package netproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"
)

const probeTimeout = 5 * time.Second

// Probe verifies that an outbound proxy URL is syntactically valid and reachable:
// for socks5/socks5h it completes the RFC 1928/1929 greeting (and username/password
// auth when credentials are supplied); for http it checks TCP connectivity; for https
// it completes a TLS handshake. Returns the round-trip duration on success.
func Probe(ctx context.Context, rawURL string) (time.Duration, error) {
	if err := ValidateURL(rawURL); err != nil {
		return 0, err
	}

	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return 0, err
	}

	scheme := strings.ToLower(u.Scheme)
	host := u.Hostname()
	port := u.Port()

	if port == "" {
		switch scheme {
		case SchemeHTTP:
			port = "80"
		case SchemeHTTPS:
			port = "443"
		}
	}

	addr := net.JoinHostPort(host, port)

	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	start := time.Now()
	dialer := &net.Dialer{Timeout: probeTimeout}

	switch scheme {
	case SchemeHTTP:
		conn, err := dialer.DialContext(probeCtx, "tcp", addr)
		if err != nil {
			return 0, err
		}

		_ = conn.Close()

		return time.Since(start), nil
	case SchemeHTTPS:
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config:    &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
		}

		conn, err := tlsDialer.DialContext(probeCtx, "tcp", addr)
		if err != nil {
			return 0, err
		}

		_ = conn.Close()

		return time.Since(start), nil
	case SchemeSOCKS5, SchemeSOCKS5H:
		conn, err := dialer.DialContext(probeCtx, "tcp", addr)
		if err != nil {
			return 0, err
		}

		defer func() { _ = conn.Close() }()

		if deadline, ok := probeCtx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		}

		if err := probeSOCKS5(conn, u.User); err != nil {
			return 0, err
		}

		return time.Since(start), nil
	default:
		return 0, errors.New("unsupported proxy scheme")
	}
}

func probeSOCKS5(conn net.Conn, user *url.Userinfo) error {
	greeting := []byte{0x05, 0x01, 0x00}
	if user != nil {
		greeting = []byte{0x05, 0x02, 0x00, 0x02}
	}

	if _, err := conn.Write(greeting); err != nil {
		return fmt.Errorf("SOCKS5 greeting write: %w", err)
	}

	var reply [2]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return fmt.Errorf("SOCKS5 greeting read: %w", err)
	}

	if reply[0] != 0x05 {
		return fmt.Errorf("unexpected SOCKS version %d", reply[0])
	}

	switch reply[1] {
	case 0x00:
		return nil
	case 0x02:
		if user == nil {
			return errors.New("SOCKS5 proxy requires username/password authentication")
		}

		username := user.Username()
		password, _ := user.Password()

		if len(username) > 255 || len(password) > 255 {
			return errors.New("SOCKS5 credentials exceed 255 bytes")
		}

		auth := make([]byte, 0, 3+len(username)+len(password))
		auth = append(auth, 0x01, byte(len(username))) //nolint:gosec // G115: len(username) <= 255 verified above
		auth = append(auth, username...)
		auth = append(auth, byte(len(password))) //nolint:gosec // G115: len(password) <= 255 verified above
		auth = append(auth, password...)

		if _, err := conn.Write(auth); err != nil {
			return fmt.Errorf("SOCKS5 auth write: %w", err)
		}

		var authReply [2]byte
		if _, err := io.ReadFull(conn, authReply[:]); err != nil {
			return fmt.Errorf("SOCKS5 auth read: %w", err)
		}

		if authReply[0] != 0x01 {
			return fmt.Errorf("unexpected SOCKS5 auth version %d", authReply[0])
		}

		if authReply[1] != 0x00 {
			return errors.New("SOCKS5 authentication failed")
		}

		return nil
	case 0xFF:
		return errors.New("SOCKS5 proxy rejected authentication methods")
	default:
		return fmt.Errorf("unsupported SOCKS5 auth method %d", reply[1])
	}
}
