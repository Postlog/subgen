package ruleset

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// Checker probes a rule-provider URL without persisting anything. It is stateless
// (one HTTP client per process) with a small concurrency semaphore to bound memory on
// RAM-constrained hosts.
type Checker struct {
	hc  *http.Client
	sem chan struct{}
}

// NewChecker builds a Checker with SSRF protection (blocks non-public IPs) and a short timeout.
func NewChecker() *Checker {
	return NewCheckerWithClient(NewSafeHTTPClient(15 * time.Second))
}

// NewCheckerWithClient builds a Checker over a caller-supplied HTTP client.
func NewCheckerWithClient(hc *http.Client) *Checker {
	if hc == nil {
		hc = NewSafeHTTPClient(15 * time.Second)
	}

	return &Checker{
		hc:  hc,
		sem: make(chan struct{}, 2),
	}
}

// Check fetches rawURL and reports whether it is reachable, the file is present, and the
// content matches the declared format (mrs / yaml / text). Content validation streams mrs
// and text in constant memory and caps YAML probes at 8 MiB.
func (c *Checker) Check(ctx context.Context, rawURL, format string) entity.RulesetCheckResult {
	if err := validateTargetURL(rawURL); err != nil {
		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: err.Error()}
	}

	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: "probe canceled"}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(rawURL), nil)
	if err != nil {
		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: "invalid URL"}
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: netDetail(err)}
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckHTTPError, Status: resp.StatusCode}
	}

	return checkStream(resp.Body, resp.StatusCode, format)
}

func checkStream(body io.Reader, status int, format string) entity.RulesetCheckResult {
	switch strings.ToLower(format) {
	case "mrs":
		var hdr [4]byte

		n, err := io.ReadFull(body, hdr[:])
		if n == 0 && errors.Is(err, io.EOF) {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckEmpty}
		}

		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: netDetail(err)}
		}

		restLimit := maxMRSMirrorBytes - int64(n)

		rest, copyErr := io.Copy(io.Discard, io.LimitReader(body, restLimit+1))
		if copyErr != nil {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: netDetail(copyErr)}
		}

		total := int64(n) + rest
		if total > maxMRSMirrorBytes {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: "response exceeds size limit"}
		}

		if n < 4 || hdr != [4]byte{0x28, 0xB5, 0x2F, 0xFD} {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckFormatMismatch, Size: int(total)}
		}

		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckOK, Status: status, Size: int(total)}

	case "yaml":
		data, err := io.ReadAll(io.LimitReader(body, maxYAMLCheckBytes+1))
		if err != nil {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: netDetail(err)}
		}

		if len(data) == 0 {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckEmpty}
		}

		if len(data) > maxYAMLCheckBytes {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: "YAML provider exceeds 8 MiB probe limit"}
		}

		if !matchesFormat(bytes.NewReader(data), "yaml") {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckFormatMismatch, Size: len(data)}
		}

		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckOK, Status: status, Size: len(data)}

	default:
		cr := &countingReader{r: io.LimitReader(body, maxTextMirrorBytes+1)}

		ok := isRuleText(cr)
		if cr.err != nil && !errors.Is(cr.err, io.EOF) {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: netDetail(cr.err)}
		}

		if cr.n == 0 {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckEmpty}
		}

		if cr.n > maxTextMirrorBytes {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckUnreachable, Detail: "response exceeds size limit"}
		}

		if !ok {
			return entity.RulesetCheckResult{Outcome: entity.RulesetCheckFormatMismatch, Size: int(cr.n)}
		}

		return entity.RulesetCheckResult{Outcome: entity.RulesetCheckOK, Status: status, Size: int(cr.n)}
	}
}

type countingReader struct {
	r   io.Reader
	n   int64
	err error
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)

	c.n += int64(n)
	if err != nil {
		c.err = err
	}

	return n, err
}

// netDetail trims a verbose net/url error down to its innermost safe message without
// leaking URLs or credentials.
func netDetail(err error) string {
	var uErr *url.Error
	if errors.As(err, &uErr) {
		err = uErr.Err
	}

	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && i+2 < len(msg) {
		return msg[i+2:]
	}

	return msg
}
