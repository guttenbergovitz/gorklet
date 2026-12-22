// Package server is the HTTP layer: /healthz, GET /load, POST /cache/cleanup,
// and GET /metrics.
package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zeebo/blake3"
	"golang.org/x/sync/singleflight"

	"github.com/guttenbergovitz/gorklet/internal/cache"
	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/limits"
	"github.com/guttenbergovitz/gorklet/internal/metrics"
	"github.com/guttenbergovitz/gorklet/internal/origin"
	"github.com/guttenbergovitz/gorklet/internal/plan"
	"github.com/guttenbergovitz/gorklet/internal/sign"
	"github.com/guttenbergovitz/gorklet/internal/spec"
	"github.com/guttenbergovitz/gorklet/internal/transform"
	"github.com/guttenbergovitz/gorklet/internal/watermark"
)

// Server holds the origin, cache, metrics and in-flight coalescing state.
type Server struct {
	cfg     config.Config
	local   *origin.Local // nil when [origins.local] is disabled
	remote  *origin.HTTP  // nil when [origins.http] is disabled
	s3      *origin.S3    // nil when [origins.s3] is disabled
	gates   *limits.Gates // concurrency and memory gates shared by all misses
	cache   *cache.FS
	epochs  *cache.Epochs // purge-vs-write linearisation over cache
	metrics *metrics.Registry
	group   singleflight.Group
	wms     *watermark.Registry
}

// New validates the configuration, opens the origin root and cache directory,
// and clears the cache when its render or watermark markers no longer match.
func New(cfg config.Config) (*Server, error) {
	return build(cfg, true)
}

// Validate runs the same checks as New without touching the filesystem beyond
// reading the origin root and watermarks. It never creates or clears the cache,
// so `gorklet -check` is safe to run against a live cache.
func Validate(cfg config.Config) error {
	_, err := build(cfg, false)
	return err
}

func build(cfg config.Config, mutate bool) (*Server, error) {
	if err := plan.ValidatePresets(cfg); err != nil {
		return nil, err
	}
	var err error
	var local *origin.Local
	if cfg.Origins.Local.Enabled {
		var l *origin.Local
		l, err = origin.NewLocal(cfg.Origins.Local.Root, cfg.Limits.MaxInputBytes)
		if err != nil {
			return nil, err
		}
		local = l
	}
	var remote *origin.HTTP
	if h := cfg.Origins.HTTP; h.Enabled {
		remote = origin.NewHTTP(origin.HTTPConfig{
			Allowlist:      origin.NewHostAllowlist(h.AllowedHosts),
			MaxBytes:       cfg.Limits.MaxInputBytes,
			Timeout:        time.Duration(h.TimeoutSecs) * time.Second,
			ConnectTimeout: time.Duration(h.ConnectTimeoutSecs) * time.Second,
			MaxRedirects:   h.MaxRedirects,
		})
	}
	if cfg.Origins.Local.Enabled {
		if err = checkCacheDirOverlap(cfg.Cache.Dir, cfg.Origins.Local.Root); err != nil {
			return nil, err
		}
	}
	var c *cache.FS
	if mutate {
		var fs *cache.FS
		fs, err = cache.NewFS(cfg.Cache.Dir, cfg.Cache.MaxEntryBytes)
		if err != nil {
			return nil, err
		}
		c = fs.WithRetention(retention(cfg.Cache))
		// Startup, before any request: no write is in flight, so leftovers are safe to remove.
		if err = c.RemoveOrphanTemps(time.Now()); err != nil {
			return nil, err
		}
		// The animation policy is part of the marker: switching it changes the bytes
		// produced for animated GIFs under an unchanged key, so the cache is cleared.
		var removed int64
		removed, err = c.EnsureRenderVersion(cache.RenderVersion + " animation=" + cfg.Limits.AnimationPolicy)
		if err != nil {
			return nil, err
		}
		if removed > 0 {
			slog.Info("cache cleared for new render version", "version", cache.RenderVersion, "files", removed)
		}
	}
	var s3 *origin.S3
	if c := cfg.Origins.S3; c.Enabled {
		pathStyle := c.Endpoint != "" // murklet: path style by default when an endpoint is set
		if c.PathStyle != nil {
			pathStyle = *c.PathStyle
		}
		var creds *origin.S3Credentials
		if c.AccessKeyID != "" {
			creds = &origin.S3Credentials{AccessKeyID: c.AccessKeyID, SecretAccessKey: c.SecretAccessKey}
		}
		if s3, err = origin.NewS3(origin.S3Config{
			Bucket:         c.Bucket,
			Region:         c.Region,
			Endpoint:       c.Endpoint,
			PathStyle:      pathStyle,
			Prefix:         c.Prefix,
			Credentials:    creds,
			MaxBytes:       cfg.Limits.MaxInputBytes,
			Timeout:        time.Duration(c.TimeoutSecs) * time.Second,
			ConnectTimeout: time.Duration(c.ConnectTimeoutSecs) * time.Second,
		}); err != nil {
			return nil, err
		}
	}
	wms, err := watermark.Load(cfg.Watermarks, cfg.Limits.MaxInputBytes, limitsOf(cfg.Limits))
	if err != nil {
		return nil, err
	}
	if mutate {
		wmRemoved, err := c.EnsureWatermarks(wms.Digests())
		if err != nil {
			return nil, err
		}
		if wmRemoved > 0 {
			slog.Info("cache cleared for changed watermarks", "files", wmRemoved)
		}
	} else {
		return nil, nil
	}
	gates := limits.New(
		cfg.Limits.MaxPendingTransforms,
		cfg.Limits.MaxConcurrentFetches,
		cfg.Limits.MaxConcurrentTransforms,
		cfg.Limits.MaxInFlightSourceBytes,
		cfg.Limits.MaxInFlightDecodedBytes,
		time.Duration(cfg.Limits.TransformQueueTimeoutSecs)*time.Second,
	)
	return &Server{cfg: cfg, local: local, remote: remote, s3: s3, gates: gates, cache: c, epochs: cache.NewEpochs(c), metrics: metrics.New(), wms: wms}, nil
}

// Handler returns the routed HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /load", s.load)
	mux.HandleFunc("POST /cache/cleanup", s.cleanup)
	mux.HandleFunc("POST /cache/purge", s.purge)
	if s.cfg.Server.MetricsEnabled {
		mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
			if !s.metricsAuthorized(r) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
				http.Error(w, "metrics token required", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
			s.metrics.Write(w)
		})
	}
	return mux
}

func (s *Server) load(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	if s.cfg.Server.SigningSecret != "" {
		if err := sign.Verify([]byte(s.cfg.Server.SigningSecret), r.URL.RawQuery); err != nil {
			msg := "signature required or invalid"
			if errors.Is(err, sign.ErrExpired) {
				msg = "signature expired"
			}
			s.fail(w, start, "none", http.StatusUnauthorized, msg)
			return
		}
	}

	p, err := plan.Resolve(s.cfg, r.URL.Query(), r.Header.Get("Accept"))
	if err != nil {
		s.fail(w, start, "none", errStatus(err), clientText(err))
		return
	}

	data, diag, format, hit, shared, err := s.get(r.Context(), p)
	if err != nil {
		s.failTransform(w, start, err)
		return
	}

	cacheLabel := "miss"
	switch {
	case hit:
		cacheLabel = "hit"
	case shared:
		cacheLabel = "coalesced"
	}
	etag := etagOf(data)
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", p.CacheControl)
	// Coalesced followers report HIT, as murklet does: they were served without
	// doing the work, and only the request that did it reports MISS.
	h.Set("X-Cache", map[string]string{"hit": "HIT", "miss": "MISS", "coalesced": "HIT"}[cacheLabel])
	if p.Negotiated {
		h.Set("Vary", "Accept")
	}
	if inm := r.Header.Get("If-None-Match"); inm != "" && inm == etag {
		s.record(start, cacheLabel, p, http.StatusNotModified)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", contentType(format))
	h.Set("Content-Length", strconv.Itoa(len(data)))
	if s.cfg.Server.DiagnosticHeaders && diag != nil && !shared && !hit {
		writeDiagnostics(h, diag)
	}
	s.record(start, cacheLabel, p, http.StatusOK)
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

// get returns the variant bytes from cache, or produces them once per digest.
// It reports whether the cache hit and whether this caller shared another's work.
// The request context is detached before singleflight: one client leaving must not
// cancel a fetch other clients wait on. The client timeouts still bound it.
func (s *Server) get(ctx context.Context, p plan.Plan) (data []byte, diag *diagnostics, format spec.Format, hit, shared bool, err error) {
	data, hit, err = s.cache.Get(p.Key)
	if err != nil {
		s.metrics.CacheError()
		slog.Error("cache read", "err", err)
		hit = false
	}
	if hit {
		return data, nil, p.Spec.Format, true, false, nil
	}
	// singleflight reports shared to the leader too once anyone joins, so leadership
	// is tracked here: only the leader runs the function.
	led := false
	v, err, _ := s.group.Do(p.Key.Digest, func() (any, error) {
		led = true
		return s.produce(context.WithoutCancel(ctx), p)
	})
	shared = !led
	if err != nil {
		return nil, nil, "", false, shared, err
	}
	r := v.(*rendition)
	return r.bytes, r.diag, r.format, false, shared, nil
}

// rendition is what a miss produces, shared by every request coalesced onto it.
type rendition struct {
	bytes  []byte
	diag   *diagnostics
	format spec.Format // the format actually returned; differs from the request only under passthrough
}

// diagnostics describes one miss. Only the request that did the work reports it;
// coalesced followers, which did not, get none.
type diagnostics struct {
	origW, origH int
	procW, procH int
	origSize     int
	procSize     int
	format       string
	quality      int
	filter       string
}

// produce runs on a cache miss, once per digest thanks to singleflight.
func (s *Server) produce(ctx context.Context, p plan.Plan) (*rendition, error) {
	// Only the singleflight leader gets here, so followers never take a pending slot.
	releasePending, err := s.gates.TryPending()
	if err != nil {
		return nil, err
	}
	defer releasePending()

	end := s.metrics.BeginTransform()
	defer end()
	t0 := time.Now()

	res := s.gates.Reserve()
	defer res.Release()

	releaseFetch, err := s.gates.AcquireFetch(ctx)
	if err != nil {
		return nil, err
	}
	// Taken before the fetch: a purge after this point must stop the write below.
	epoch := s.epochs.Token(p.Key.SourceDigest)
	raw, err := s.fetch(ctx, p, res)
	releaseFetch()
	if err != nil {
		return nil, err
	}
	origSize := len(raw)

	releaseTransform, err := s.gates.AcquireTransform(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseTransform()
	// One deadline for the whole transform, counted from the moment the slot is held.
	lim := s.transformLimits(p)

	// Passthrough returns a bare request's animation unchanged, as murklet does. A
	// request that transforms the image is honoured: it goes through the normal path.
	if s.cfg.Limits.AnimationPolicy == config.AnimationPassthrough && !p.Transformed {
		if err = transform.GuardHeader(raw, limitsOf(s.cfg.Limits)); err != nil {
			return nil, err
		}
		if f, ok := transform.AnimatedFormat(raw); ok && (!p.FormatRequested || p.Spec.Format == f) {
			// Passthrough returns the source format, so the policy applies to it too.
			if !p.FormatPermitted(f) {
				return nil, fmt.Errorf("%w: output format %q is not permitted for origin '%s'", plan.ErrForbidden, f, p.Origin)
			}
			return s.passthrough(p, epoch, raw, f)
		}
	}

	// Reserve the decoded copy and a working copy before allocating them. The
	// dimensions come from the header, which GuardHeader already bounded.
	dw, dh, err := transform.Dimensions(raw)
	if err != nil {
		return nil, err
	}
	frames, err := s.animationFrames(p, raw)
	if err != nil {
		return nil, err
	}
	// The charge covers what is really allocated: the decoded source, the output
	// (which can be far larger than the source when it is upscaled), and for
	// animations every frame, decoded and encoded, plus the working canvas.
	srcPx := int64(dw) * int64(dh)
	ownW, ownH := transform.OutputSize(dw, dh, p.Spec)
	outPx := int64(ownW) * int64(ownH)
	largest := max(srcPx, outPx)
	charge := (srcPx + outPx) * 4 * 2
	if frames > 1 {
		charge = int64(frames)*(srcPx+outPx)*2 + 3*largest*4
	}
	if err = res.GrowDecoded(ctx, charge); err != nil {
		return nil, err
	}
	var wm *image.NRGBA
	if p.Spec.Watermark != nil {
		var ok bool
		if wm, ok = s.wms.Get(p.Spec.Watermark.Name); !ok {
			return nil, fmt.Errorf("%w: watermark %q is not loaded", spec.ErrInvalid, p.Spec.Watermark.Name)
		}
	}
	var res2 transform.Result
	origW, origH := dw, dh
	if frames > 1 {
		res2, err = transform.ProcessAnimatedGIF(raw, p.Spec, wm, lim, s.cfg.Limits.MaxAnimationFrames)
	} else {
		var img *image.NRGBA
		if img, err = transform.Decode(raw, lim); err != nil {
			return nil, err
		}
		origW, origH = img.Bounds().Dx(), img.Bounds().Dy()
		res2, err = transform.Process(img, p.Spec, wm, lim)
	}
	if err != nil {
		return nil, err
	}
	s.metrics.ObserveDuration(time.Since(t0).Seconds())
	s.metrics.Transform(p.Origin, string(p.Spec.Format))
	if _, err := s.epochs.Store(epoch, p.Key, res2.Bytes); err != nil {
		// A failed cache write does not fail the request.
		s.metrics.CacheError()
		slog.Error("cache write", "err", err)
	}
	return &rendition{
		bytes:  res2.Bytes,
		format: p.Spec.Format,
		diag: &diagnostics{
			origW: origW, origH: origH,
			procW: res2.Width, procH: res2.Height,
			origSize: origSize, procSize: len(res2.Bytes),
			format:  string(p.Spec.Format),
			quality: p.Spec.Q,
			filter:  filterLabel(res2),
		},
	}, nil
}

// animationFrames returns the frame count when this request resizes every frame
// of an animated GIF (animation_policy = "resize", output GIF), and 1 otherwise.
// It refuses an animation above limits.max_animation_frames before any frame is
// decoded.
func (s *Server) animationFrames(p plan.Plan, raw []byte) (int, error) {
	if s.cfg.Limits.AnimationPolicy != config.AnimationResize || p.Spec.Format != spec.GIF || !transform.IsGIF(raw) {
		return 1, nil
	}
	if err := transform.GuardHeader(raw, limitsOf(s.cfg.Limits)); err != nil {
		return 0, err
	}
	n := transform.GIFFrameCount(raw, s.cfg.Limits.MaxAnimationFrames+1)
	if n > s.cfg.Limits.MaxAnimationFrames {
		return 0, transform.ErrTooManyFrames
	}
	if n < 2 {
		return 1, nil
	}
	return n, nil
}

// passthrough serves an animated source unchanged, as murklet does under
// animation_policy = "passthrough": no resize, filters or watermark, the source
// format, and the original bytes. It is stored under the key of the format it
// returns, so a later request for that format hits the cache.
func (s *Server) passthrough(p plan.Plan, epoch cache.Token, raw []byte, f spec.Format) (*rendition, error) {
	key := p.Key
	if f != p.Spec.Format {
		es := p.Spec
		es.Format = f
		key = spec.Key(p.Origin, p.Source, es)
	}
	if _, err := s.epochs.Store(epoch, key, raw); err != nil {
		s.metrics.CacheError()
		slog.Error("cache write", "err", err)
	}
	w, h, err := transform.Dimensions(raw)
	if err != nil {
		return nil, err
	}
	s.metrics.Transform(p.Origin, string(f))
	// Diagnostics as murklet reports them: same dimensions in and out, and the
	// filter the request would have picked for an unchanged size.
	auto := p.Spec.Filter == ""
	filter := p.Spec.ResolvedFilter(w, h, w, h)
	if auto {
		filter += " (auto-selected)"
	}
	return &rendition{
		bytes:  raw,
		format: f,
		diag: &diagnostics{
			origW: w, origH: h, procW: w, procH: h,
			origSize: len(raw), procSize: len(raw),
			format:  string(f),
			quality: p.Spec.Q,
			filter:  filter,
		},
	}, nil
}

// filterLabel is the x-resize-filter value: the filter name, with murklet's
// suffix when it was chosen by default.
func filterLabel(r transform.Result) string {
	if r.AutoFilter {
		return r.Filter + " (auto-selected)"
	}
	return r.Filter
}

// sizeReduction is murklet's x-size-reduction: the percentage saved, two decimals.
func sizeReduction(orig, proc int) string {
	if orig == 0 {
		return "0.00%"
	}
	pct := float64(orig-proc) / float64(orig) * 100
	return fmt.Sprintf("%.2f%%", pct)
}

// writeDiagnostics adds the extended x-original-* and x-processed-* headers.
func writeDiagnostics(h http.Header, d *diagnostics) {
	h.Set("X-Original-Width", strconv.Itoa(d.origW))
	h.Set("X-Original-Height", strconv.Itoa(d.origH))
	h.Set("X-Processed-Width", strconv.Itoa(d.procW))
	h.Set("X-Processed-Height", strconv.Itoa(d.procH))
	h.Set("X-Original-Size", strconv.Itoa(d.origSize))
	h.Set("X-Processed-Size", strconv.Itoa(d.procSize))
	h.Set("X-Size-Reduction", sizeReduction(d.origSize, d.procSize))
	h.Set("X-Format", d.format)
	h.Set("X-Quality", strconv.Itoa(d.quality))
	h.Set("X-Resize-Filter", d.filter)
}

// fetch reads the source bytes from the origin the plan selected.
func (s *Server) fetch(ctx context.Context, p plan.Plan, res origin.Reserver) ([]byte, error) {
	switch p.Origin {
	case plan.OriginHTTP:
		return s.remote.Fetch(ctx, p.Source, res)
	case plan.OriginS3:
		return s.s3.Fetch(ctx, p.Source, res)
	}
	return s.local.Fetch(ctx, p.Source, res)
}

// retention converts the cache config to the TTL and budget the cache enforces.
// Zero means disabled.
func retention(c config.Cache) (time.Duration, int64) {
	var ttl time.Duration
	if c.TTLSecs != nil {
		ttl = time.Duration(*c.TTLSecs) * time.Second
	}
	var maxTotal int64
	if c.MaxTotalBytes != nil {
		maxTotal = *c.MaxTotalBytes
	}
	return ttl, maxTotal
}

// RunSweeps evicts expired and over-budget variants: once at start, then every
// sweep_interval_secs until ctx is done. It returns at once when neither a TTL
// nor a budget is configured.
func (s *Server) RunSweeps(ctx context.Context) {
	ttl, maxTotal := retention(s.cfg.Cache)
	if ttl == 0 && maxTotal == 0 {
		return
	}
	ticker := time.NewTicker(time.Duration(s.cfg.Cache.SweepIntervalSecs) * time.Second)
	defer ticker.Stop()
	for {
		s.sweepOnce()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) sweepOnce() {
	rep, err := s.cache.Evict(time.Now())
	if err != nil {
		slog.Warn("cache eviction sweep failed", "err", err)
		return
	}
	if rep.ExpiredRemoved > 0 || rep.EvictedForSize > 0 {
		slog.Info("cache eviction sweep completed",
			"expired_removed", rep.ExpiredRemoved,
			"evicted_for_size", rep.EvictedForSize,
			"freed_bytes", rep.FreedBytes,
			"remaining_entries", rep.RemainingEntries,
			"remaining_bytes", rep.RemainingBytes)
	}
}

// cleanupAuthorized checks the shared cleanup token. Without a configured token
// metricsAuthorized accepts every request when no metrics_token is configured, and
// otherwise requires "Authorization: Bearer <metrics_token>".
func (s *Server) metricsAuthorized(r *http.Request) bool {
	tok := s.cfg.Server.MetricsToken
	if tok == "" {
		return true
	}
	const prefix = "Bearer "
	got := r.Header.Get("Authorization")
	if !strings.HasPrefix(got, prefix) {
		got = ""
	} else {
		got = strings.TrimPrefix(got, prefix)
	}
	a, b := sha256.Sum256([]byte(tok)), sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// the endpoints are closed, as in murklet.
func (s *Server) cleanupAuthorized(r *http.Request) bool {
	tok := s.cfg.Server.CleanupToken
	got := r.Header.Get("X-Cache-Cleanup-Token")
	// Compare fixed-length digests: ConstantTimeCompare returns at once on a length
	// mismatch, which would leak the token's length.
	a, b := sha256.Sum256([]byte(tok)), sha256.Sum256([]byte(got))
	return tok != "" && subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// purge handles POST /cache/purge?url=, which requires the url.
func (s *Server) purge(w http.ResponseWriter, r *http.Request) {
	if !s.cleanupAuthorized(r) {
		httpError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	url := r.URL.Query().Get("url")
	if url == "" {
		httpError(w, http.StatusBadRequest, "query parameter 'url' is required")
		return
	}
	s.purgeSource(w, url)
}

// cleanup handles POST /cache/cleanup. With ?url= it purges one source; without
// it, every cached variant is removed.
func (s *Server) cleanup(w http.ResponseWriter, r *http.Request) {
	if !s.cleanupAuthorized(r) {
		httpError(w, http.StatusUnauthorized, "unauthorised")
		return
	}
	if url := r.URL.Query().Get("url"); url != "" {
		s.purgeSource(w, url)
		return
	}
	if _, err := s.epochs.CleanupAll(); err != nil {
		slog.Error("cache cleanup", "err", err)
		httpError(w, http.StatusInternalServerError, "internal image processing error")
		return
	}
	s.metrics.CacheCleanup()
	_, _ = fmt.Fprint(w, "Cache cleaned successfully")
}

func (s *Server) purgeSource(w http.ResponseWriter, url string) {
	digest := spec.SourceDigest(plan.OriginID(url), url)
	n, err := s.epochs.Purge(digest)
	if err != nil {
		slog.Error("cache purge", "err", err)
		httpError(w, http.StatusInternalServerError, "internal image processing error")
		return
	}
	s.metrics.CacheCleanup()
	_, _ = fmt.Fprintf(w, "Purged %d cached entries for source", n)
}

// fail writes an error response and records it.
func (s *Server) fail(w http.ResponseWriter, start time.Time, cache string, code int, msg string) {
	httpError(w, code, msg)
	s.metrics.Load(cache, statusLabel(code))
	slog.Info("load", "cache", cache, "status", code, "duration_ms", ms(start))
}

// failTransform answers a transform or fetch failure. A saturated gate is
// counted per reason and answered 503 with Retry-After, as murklet does.
func (s *Server) failTransform(w http.ResponseWriter, start time.Time, err error) {
	if busy, ok := errors.AsType[limits.Busy](err); ok {
		s.metrics.Backpressure(string(busy.Reason))
		w.Header().Set("Retry-After", "2")
	}
	s.fail(w, start, "none", transformStatus(err), userMessage(err))
}

// record logs and counts a successful /load response.
func (s *Server) record(start time.Time, cache string, p plan.Plan, code int) {
	s.metrics.Load(cache, statusLabel(code))
	slog.Info("load",
		"origin", p.Origin,
		"format", string(p.Spec.Format),
		"cache", cache,
		"status", code,
		"duration_ms", ms(start),
	)
}

func ms(start time.Time) float64 {
	return float64(time.Since(start).Microseconds()) / 1000
}

func statusLabel(code int) string {
	switch {
	case code == http.StatusNotModified:
		return "304"
	case code >= 500:
		return "5xx"
	case code >= 400:
		return "4xx"
	}
	return "200"
}

// errStatus maps a plan error to an HTTP status.
func errStatus(err error) int {
	return plan.HTTPStatus(err)
}

// transformStatus maps a fetch, decode or encode error to an HTTP status.
func transformStatus(err error) int {
	switch {
	case errors.Is(err, origin.ErrInvalidPath):
		return http.StatusBadRequest
	case errors.Is(err, origin.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, origin.ErrPathEscape), errors.Is(err, origin.ErrNotRegular),
		errors.Is(err, origin.ErrHostNotAllowed), errors.Is(err, origin.ErrForbiddenIP),
		errors.Is(err, plan.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, origin.ErrTimeout), errors.Is(err, transform.ErrDeadline):
		return http.StatusGatewayTimeout
	case isBusy(err):
		return http.StatusServiceUnavailable
	case errors.Is(err, origin.ErrTooManyRedirects), errors.Is(err, origin.ErrUpstream):
		return http.StatusBadGateway
	case errors.Is(err, limits.ErrDecodedTooLarge), errors.Is(err, origin.ErrTooLarge), errors.Is(err, transform.ErrTooManyPixels), errors.Is(err, transform.ErrTooManyFrames), errors.Is(err, cache.ErrTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, transform.ErrUnsupportedMedia):
		return http.StatusUnsupportedMediaType
	}
	return http.StatusInternalServerError
}

// clientText is the body for a plan error: the reason alone, as murklet writes
// it. The sentinel prefix exists so callers can use errors.Is, not for clients.
func clientText(err error) string {
	if pe, ok := errors.AsType[*origin.PathError](err); ok {
		return pe.Reason
	}
	for _, sentinel := range []error{spec.ErrInvalid, plan.ErrForbidden} {
		if prefix := sentinel.Error() + ": "; strings.HasPrefix(err.Error(), prefix) {
			return strings.TrimPrefix(err.Error(), prefix)
		}
	}
	return err.Error()
}

// userMessage is the client-facing text; internal errors never leak details.
func userMessage(err error) string {
	if pe, ok := errors.AsType[*origin.PathError](err); ok {
		return pe.Reason
	}
	if errors.Is(err, plan.ErrForbidden) {
		return clientText(err) // the same text as a refusal made in the plan
	}
	switch transformStatus(err) {
	case http.StatusBadRequest:
		return "invalid source path"
	case http.StatusNotFound:
		return "image not found"
	case http.StatusForbidden:
		return "source not allowed"
	case http.StatusRequestEntityTooLarge:
		return "source or output too large"
	case http.StatusUnsupportedMediaType:
		return "unsupported source image"
	}
	slog.Error("transform", "err", err)
	return "processing failed"
}

// httpError writes msg as the exact body, with no trailing newline, as murklet
// does, so error bodies match byte for byte.
func httpError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(msg))
}

// etagOf is a strong ETag: 32 hex chars of BLAKE3 over the variant bytes.
func etagOf(data []byte) string {
	sum := blake3.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func contentType(f spec.Format) string {
	switch f {
	case spec.JPEG:
		return "image/jpeg"
	case spec.PNG:
		return "image/png"
	case spec.GIF:
		return "image/gif"
	case spec.WebP:
		return "image/webp"
	case spec.AVIF:
		return "image/avif"
	}
	return "application/octet-stream"
}

func isBusy(err error) bool {
	var busy limits.Busy
	return errors.As(err, &busy)
}

// limitsOf maps the configured source and output bounds onto the transform package.
// transformLimits returns the limits for one transform, with its run-time deadline.
func (s *Server) transformLimits(p plan.Plan) transform.Limits {
	l := limitsOf(s.cfg.Limits)
	l.MaxTargetDimension = p.MaxTarget
	l.Deadline = time.Now().Add(time.Duration(s.cfg.Limits.TransformDeadlineSecs) * time.Second)
	return l
}

func limitsOf(l config.Limits) transform.Limits {
	return transform.Limits{
		MaxSourceDimension: l.MaxSourceDimension,
		MaxPixels:          l.MaxDecodedPixels,
		MaxTargetDimension: l.MaxTargetDimension,
	}
}

// checkCacheDirOverlap refuses a cache directory that is the origin root, inside
// it, or above it. Cleanup deletes every two-hex-digit directory under cache.dir,
// so an overlap would delete source files. Symlinks are resolved on both sides.
func checkCacheDirOverlap(cacheDir, originRoot string) error {
	root, err := filepath.EvalSymlinks(originRoot)
	if err != nil {
		return fmt.Errorf("origin root: %w", err)
	}
	cache, err := resolveExisting(cacheDir)
	if err != nil {
		return fmt.Errorf("cache.dir: %w", err)
	}
	if within(cache, root) || within(root, cache) {
		return fmt.Errorf("cache.dir %q overlaps the local origin root %q; use a separate directory", cacheDir, originRoot)
	}
	return nil
}

// resolveExisting resolves symlinks in the longest existing prefix of p, so a
// cache directory that does not exist yet is still compared by its real location.
func resolveExisting(p string) (string, error) {
	return resolveHops(p, 0)
}

// maxLinkHops bounds symlink chains, so a loop is an error rather than a hang.
const maxLinkHops = 40

func resolveHops(p string, hops int) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	var rest []string
	for cur := abs; ; {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(append([]string{resolved}, reverse(rest)...)...), nil
		}
		// A dangling link is not resolved by EvalSymlinks. Follow its target by hand,
		// so the check sees where a later MkdirAll would create the directory.
		if fi, lerr := os.Lstat(cur); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			if hops >= maxLinkHops {
				return "", errors.New("cache.dir: too many symbolic links")
			}
			target, rerr := os.Readlink(cur)
			if rerr != nil {
				return "", rerr
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(cur), target)
			}
			return resolveHops(filepath.Join(append([]string{target}, reverse(rest)...)...), hops+1)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		rest = append(rest, filepath.Base(cur))
		cur = parent
	}
}

func reverse(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[len(s)-1-i] = v
	}
	return out
}

// within reports whether p is base or lies under it.
func within(p, base string) bool {
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
