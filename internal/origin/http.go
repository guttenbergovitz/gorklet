package origin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/guttenbergovitz/gorklet/internal/limits"
)

// Errors returned by the HTTP origin. Each maps to one HTTP status in the server.
var (
	ErrTooManyRedirects = errors.New("remote origin exceeded the redirect limit")
	// ErrUpstream reports an origin that answered with an error status.
	ErrUpstream = errors.New("upstream origin returned an error status")
	// ErrTimeout reports an origin request that exceeded its timeout.
	ErrTimeout = errors.New("upstream origin request timed out")
)

const userAgent = "gorklet"

// HTTPConfig configures an HTTP(S) origin.
type HTTPConfig struct {
	Allowlist      HostAllowlist
	MaxBytes       int64
	Timeout        time.Duration // whole fetch, including redirects and body
	ConnectTimeout time.Duration // TCP connect and TLS handshake
	MaxRedirects   int

	// allowPrivateForTest disables the IP-range checks so tests can use an
	// httptest server on 127.0.0.1. The allowlist still applies. Never set in production.
	allowPrivateForTest bool
	// allowAnyPortForTest ignores the port rule, so an httptest server on a random port
	// can be reached. The host rule still applies. Never set in production.
	allowAnyPortForTest bool
}

// HTTP fetches source images over HTTP(S) from allowlisted hosts. Defences:
//   - the allowlist is deny-by-default, and credentials and odd schemes are refused;
//   - every resolved address is checked before dialing, and the dialer connects to
//     the checked IP, so DNS cannot change its answer between check and connect (DNS pinning);
//   - redirects are followed by hand, and every hop goes through the same checks;
//   - proxies from the environment are ignored, so a proxy cannot bypass the checks;
//   - the body read is capped, and the whole fetch has a deadline.
type HTTP struct {
	client       *http.Client
	allow        HostAllowlist
	maxBytes     int64
	maxRedirects int
	enforceIP    bool
	anyPort      bool
}

// NewHTTP builds the origin. The http.Client never follows redirects itself.
func NewHTTP(c HTTPConfig) *HTTP {
	h := &HTTP{
		allow:        c.Allowlist,
		maxBytes:     c.MaxBytes,
		maxRedirects: c.MaxRedirects,
		enforceIP:    !c.allowPrivateForTest,
		anyPort:      c.allowAnyPortForTest,
	}
	dialer := &net.Dialer{Timeout: c.ConnectTimeout}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return h.dial(ctx, dialer, network, addr)
		},
		TLSHandshakeTimeout: c.ConnectTimeout,
		IdleConnTimeout:     30 * time.Second,
	}
	h.client = &http.Client{
		Transport: tr,
		Timeout:   c.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return h
}

// dial resolves addr, rejects the whole host if any address is forbidden (as
// murklet does), then connects to the checked IPs. It never performs a second lookup.
func (h *HTTP) dial(ctx context.Context, d *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errors.New("DNS lookup returned no addresses")
	}
	if h.enforceIP {
		for _, ip := range ips {
			if IsForbiddenIP(ip.IP) {
				return nil, ErrForbiddenIP
			}
		}
	}
	var last error
	for _, ip := range ips {
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

// Fetch returns the body of raw, or an error wrapping one of the origin sentinels.
// ctx bounds the whole fetch, in addition to the configured client timeout.
func (h *HTTP) Fetch(ctx context.Context, raw string, res Reserver) ([]byte, error) {
	cur, err := validateRemoteURL(raw, h.allow, h.enforceIP, h.anyPort)
	if err != nil {
		return nil, err
	}
	for redirects := 0; ; redirects++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cur.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidPath, err)
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := h.client.Do(req)
		if err != nil {
			return nil, transportErr(err)
		}

		if isRedirect(resp.StatusCode) {
			_ = resp.Body.Close()
			if redirects >= h.maxRedirects {
				return nil, fmt.Errorf("%w: more than %d redirects", ErrTooManyRedirects, h.maxRedirects)
			}
			loc := resp.Header.Get("Location")
			if loc == "" {
				return nil, fmt.Errorf("%w: upstream redirect missing Location header", ErrInvalidPath)
			}
			ref, err := url.Parse(loc)
			if err != nil {
				return nil, fmt.Errorf("%w: upstream redirect contained invalid URL", ErrInvalidPath)
			}
			if cur, err = validateRemoteURL(cur.ResolveReference(ref).String(), h.allow, h.enforceIP, h.anyPort); err != nil {
				return nil, err
			}
			continue
		}
		defer func() { _ = resp.Body.Close() }()
		return h.readBody(ctx, resp, res)
	}
}

func (h *HTTP) readBody(ctx context.Context, resp *http.Response, res Reserver) ([]byte, error) {
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: upstream returned 404", ErrNotFound)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: HTTP %d", ErrUpstream, resp.StatusCode)
	case resp.ContentLength > h.maxBytes:
		return nil, fmt.Errorf("%w: declared %d bytes, limit %d", ErrTooLarge, resp.ContentLength, h.maxBytes)
	}
	body, err := readBounded(ctx, resp.Body, h.maxBytes, res)
	if err != nil {
		return nil, transportErr(err)
	}
	return body, nil
}

func isRedirect(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// transportErr keeps our sentinels intact and turns timeouts into ErrTimeout.
func transportErr(err error) error {
	var busy limits.Busy
	if errors.Is(err, ErrForbiddenIP) || errors.Is(err, ErrTooLarge) || errors.As(err, &busy) {
		return err
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return ErrTimeout
	}
	// url.Error carries the full upstream URL, query included. Signed CDN URLs keep
	// their tokens there, and this text is logged, so only the cause is kept.
	if ue, ok := errors.AsType[*url.Error](err); ok {
		err = ue.Err
	}
	return fmt.Errorf("upstream request failed: %w", err)
}
