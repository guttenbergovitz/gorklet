package origin

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// emptyPayloadSHA256 is the SHA-256 of an empty body, sent with every signed GET.
const emptyPayloadSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// S3Credentials are static SigV4 credentials. String never prints the secret.
type S3Credentials struct {
	AccessKeyID     string
	SecretAccessKey string
}

// String hides the secret so credentials do not reach logs or errors.
func (c S3Credentials) String() string {
	return fmt.Sprintf("S3Credentials{access_key_id: %s, secret_access_key: [REDACTED]}", c.AccessKeyID)
}

// S3Config configures an S3-compatible origin.
type S3Config struct {
	Bucket         string
	Region         string
	Endpoint       string // optional http(s) URL for MinIO, R2 and other compatible stores
	PathStyle      bool   // <endpoint>/<bucket>/<key> instead of <bucket>.<endpoint>/<key>
	Prefix         string
	Credentials    *S3Credentials // nil sends unsigned requests (public buckets)
	MaxBytes       int64
	Timeout        time.Duration
	ConnectTimeout time.Duration
}

// S3 fetches objects from one bucket. The endpoint is operator config, so it is
// trusted: the SSRF checks of the HTTP origin do not apply here.
type S3 struct {
	client   *http.Client
	cfg      S3Config
	endpoint *url.URL
	prefix   string
}

// NewS3 validates cfg and builds the origin.
func NewS3(cfg S3Config) (*S3, error) {
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, errors.New("S3 bucket name must not be empty")
	}
	if strings.TrimSpace(cfg.Region) == "" {
		return nil, errors.New("S3 region must not be empty")
	}
	s := &S3{cfg: cfg, prefix: strings.Trim(cfg.Prefix, "/")}
	if cfg.Endpoint != "" {
		u, err := url.Parse(cfg.Endpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, errors.New("S3 endpoint must be an http or https URL with a host")
		}
		if u.User != nil {
			return nil, errors.New("S3 endpoint must not contain embedded credentials")
		}
		s.endpoint = u
	}
	dialer := &net.Dialer{Timeout: cfg.ConnectTimeout}
	s.client = &http.Client{
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: cfg.ConnectTimeout,
			IdleConnTimeout:     30 * time.Second,
		},
		Timeout: cfg.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // a redirect is an upstream error, as in murklet
		},
	}
	return s, nil
}

// Fetch reads s3://<key> (or a bare key) from the bucket.
func (s *S3) Fetch(ctx context.Context, raw string, res Reserver) ([]byte, error) {
	key, err := ValidateS3Key(raw)
	if err != nil {
		return nil, err
	}
	full := key
	if s.prefix != "" {
		full = s.prefix + "/" + key
	}
	target, host, canonicalURI, err := s.requestTarget(full)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}
	req.Header.Set("User-Agent", userAgent)
	if c := s.cfg.Credentials; c != nil {
		amzDate, dateStamp := amzTimestamps(time.Now().UTC())
		req.Header.Set("x-amz-date", amzDate)
		req.Header.Set("x-amz-content-sha256", emptyPayloadSHA256)
		req.Header.Set("Authorization", sigV4Authorization(*c, s.cfg.Region, host, canonicalURI, amzDate, dateStamp))
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, transportErr(err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: S3 HTTP %d", ErrUpstream, resp.StatusCode)
	case resp.ContentLength > s.cfg.MaxBytes:
		return nil, fmt.Errorf("%w: declared %d bytes, limit %d", ErrTooLarge, resp.ContentLength, s.cfg.MaxBytes)
	}
	body, err := readBounded(ctx, resp.Body, s.cfg.MaxBytes, res)
	if err != nil {
		return nil, transportErr(err)
	}
	return body, nil
}

// requestTarget returns the request URL, the Host header value and the canonical
// URI that SigV4 signs. Without an endpoint the AWS hosts are used; with one, the
// configured style applies (path style by default, as murklet does).
func (s *S3) requestTarget(key string) (target, host, canonicalURI string, err error) {
	encKey := encodeKeyPath(key)
	scheme := "https"
	switch {
	case s.endpoint != nil && s.cfg.PathStyle:
		scheme, host = s.endpoint.Scheme, s.endpoint.Host
		canonicalURI = strings.TrimRight(s.endpoint.Path, "/") + "/" + encodeSegment(s.cfg.Bucket) + "/" + encKey
	case s.endpoint != nil:
		scheme, host = s.endpoint.Scheme, s.cfg.Bucket+"."+s.endpoint.Host
		canonicalURI = "/" + encKey
	case s.cfg.PathStyle:
		host = "s3." + s.cfg.Region + ".amazonaws.com"
		canonicalURI = "/" + encodeSegment(s.cfg.Bucket) + "/" + encKey
	default:
		host = s.cfg.Bucket + ".s3." + s.cfg.Region + ".amazonaws.com"
		canonicalURI = "/" + encKey
	}
	u, err := url.Parse(scheme + "://" + host + canonicalURI)
	if err != nil {
		return "", "", "", fmt.Errorf("%w: failed to build S3 request URL", ErrInvalidPath)
	}
	return u.String(), host, canonicalURI, nil
}

// ValidateS3Key strips an optional s3:// prefix and checks the key lexically:
// no empty, dot or dot-dot segments, no backslashes or NUL bytes, no leading slash.
func ValidateS3Key(raw string) (string, error) {
	key := raw
	if len(raw) >= 5 && strings.EqualFold(raw[:5], "s3://") {
		key = raw[5:]
	}
	if key == "" {
		return "", fmt.Errorf("%w: S3 object key must not be empty", ErrInvalidPath)
	}
	if strings.ContainsAny(key, "\x00\\") || strings.HasPrefix(key, "/") {
		return "", fmt.Errorf("%w: S3 object key contains forbidden characters", ErrInvalidPath)
	}
	for seg := range strings.SplitSeq(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%w: S3 object key contains empty or traversal segments", ErrInvalidPath)
		}
	}
	return key, nil
}

// sigV4Authorization returns the Authorization header value for a signed S3 GET.
func sigV4Authorization(c S3Credentials, region, host, canonicalURI, amzDate, dateStamp string) string {
	const signedHeaders = "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := "host:" + host + "\n" +
		"x-amz-content-sha256:" + emptyPayloadSHA256 + "\n" +
		"x-amz-date:" + amzDate + "\n"
	canonicalRequest := "GET\n" + canonicalURI + "\n\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + emptyPayloadSHA256
	scope := dateStamp + "/" + region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))

	kDate := hmacSHA256([]byte("AWS4"+c.SecretAccessKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	return "AWS4-HMAC-SHA256 Credential=" + c.AccessKeyID + "/" + scope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// encodeSegment percent-encodes one path segment with the RFC 3986 unreserved set, as SigV4 requires.
func encodeSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func encodeKeyPath(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = encodeSegment(p)
	}
	return strings.Join(parts, "/")
}

// amzTimestamps formats t as the SigV4 date pair (YYYYMMDDTHHMMSSZ, YYYYMMDD).
func amzTimestamps(t time.Time) (amzDate, dateStamp string) {
	return t.Format("20060102T150405Z"), t.Format("20060102")
}
