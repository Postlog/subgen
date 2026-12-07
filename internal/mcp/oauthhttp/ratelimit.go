package oauthhttp

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const maxLimiterKeys = 4096

// tokenBucket implements a bounded-memory per-key token bucket rate limiter.
type tokenBucket struct {
	mu       sync.Mutex
	rate     float64 // tokens per second
	burst    float64
	entries  map[string]*bucketEntry
	now      func() time.Time
	lastGCAt time.Time
}

type bucketEntry struct {
	tokens   float64
	lastSeen time.Time
}

func newTokenBucket(perWindow int, window time.Duration) *tokenBucket {
	return &tokenBucket{
		rate:    float64(perWindow) / window.Seconds(),
		burst:   float64(perWindow),
		entries: make(map[string]*bucketEntry),
		now:     time.Now,
	}
}

func (b *tokenBucket) allow(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()

	if len(b.entries) >= maxLimiterKeys || now.Sub(b.lastGCAt) > 5*time.Minute {
		b.evictStaleLocked(now)
	}

	e, ok := b.entries[key]
	if !ok {
		if len(b.entries) >= maxLimiterKeys {
			b.evictOldestLocked()
		}

		b.entries[key] = &bucketEntry{
			tokens:   b.burst - 1,
			lastSeen: now,
		}

		return true
	}

	elapsed := now.Sub(e.lastSeen).Seconds()
	if elapsed > 0 {
		e.tokens = min(b.burst, e.tokens+elapsed*b.rate)
	}

	e.lastSeen = now
	if e.tokens < 1 {
		return false
	}

	e.tokens--

	return true
}

func (b *tokenBucket) evictStaleLocked(now time.Time) {
	b.lastGCAt = now
	idleTTL := time.Duration(b.burst/b.rate)*time.Second + time.Minute

	for k, v := range b.entries {
		if now.Sub(v.lastSeen) > idleTTL {
			delete(b.entries, k)
		}
	}
}

func (b *tokenBucket) evictOldestLocked() {
	var (
		oldestKey string
		oldestAt  time.Time
	)

	for k, v := range b.entries {
		if oldestKey == "" || v.lastSeen.Before(oldestAt) {
			oldestKey = k
			oldestAt = v.lastSeen
		}
	}

	if oldestKey != "" {
		delete(b.entries, oldestKey)
	}
}

// parseTrustedProxies converts validated CIDR/IP strings into netip.Prefix entries.
func parseTrustedProxies(raw []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(raw))

	for _, item := range raw {
		s := strings.TrimSpace(item)
		if s == "" {
			continue
		}

		if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p)
			continue
		}

		if addr, err := netip.ParseAddr(s); err == nil {
			addr = addr.Unmap()
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}

	return out
}

// clientIP extracts the effective client IP for rate limiting. X-Forwarded-For is
// honored ONLY when the immediate peer address falls within trustedProxies.
func clientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	remote := stripPort(r.RemoteAddr)

	peerAddr, err := netip.ParseAddr(remote)
	if err != nil {
		return remote
	}

	peerAddr = peerAddr.Unmap()
	if !ipTrusted(peerAddr, trustedProxies) {
		return peerAddr.String()
	}

	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return peerAddr.String()
	}

	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		cand := strings.TrimSpace(parts[i])

		addr, err := netip.ParseAddr(cand)
		if err != nil {
			continue
		}

		addr = addr.Unmap()
		if !ipTrusted(addr, trustedProxies) {
			return addr.String()
		}
	}

	return peerAddr.String()
}

func ipTrusted(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}

	return false
}

func stripPort(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return strings.TrimSpace(remoteAddr)
	}

	return host
}
