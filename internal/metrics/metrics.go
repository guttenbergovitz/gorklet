// Package metrics holds lock-free counters and renders them in the Prometheus
// text format. Label sets are fixed at construction, so there are no unbounded
// label values (never URLs or user strings).
package metrics

import (
	"fmt"
	"io"
	"math"
	"sync/atomic"
)

var (
	caches   = []string{"hit", "miss", "coalesced", "none"}
	statuses = []string{"200", "304", "4xx", "5xx"}
	origins  = []string{"local"}
	formats  = []string{"jpeg", "png", "gif", "webp", "avif"}
	// Upper bounds in seconds for the transform duration histogram.
	buckets = []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}
)

// Registry is the set of all metrics. Zero value is not usable; use New.
type Registry struct {
	loads      map[string]*atomic.Uint64 // key: cache|status
	transforms map[string]*atomic.Uint64 // key: origin|format
	cleanups   atomic.Uint64
	cacheErrs  atomic.Uint64
	backpress  map[string]*atomic.Uint64 // key: reason
	inFlight   atomic.Int64
	durBuckets []atomic.Uint64 // cumulative counts are computed on render
	durCount   atomic.Uint64
	durSumNs   atomic.Uint64
}

// New returns a registry with every counter at zero.
func New() *Registry {
	r := &Registry{
		loads:      map[string]*atomic.Uint64{},
		transforms: map[string]*atomic.Uint64{},
		backpress:  map[string]*atomic.Uint64{},
		durBuckets: make([]atomic.Uint64, len(buckets)),
	}
	for _, reason := range []string{"pending", "fetch", "transform", "budget"} {
		r.backpress[reason] = new(atomic.Uint64)
	}
	for _, c := range caches {
		for _, s := range statuses {
			r.loads[c+"|"+s] = new(atomic.Uint64)
		}
	}
	for _, o := range origins {
		for _, f := range formats {
			r.transforms[o+"|"+f] = new(atomic.Uint64)
		}
	}
	return r
}

// Load counts one /load response. Unknown labels are dropped, not created.
func (r *Registry) Load(cache, status string) {
	if c, ok := r.loads[cache+"|"+status]; ok {
		c.Add(1)
	}
}

// Transform counts one completed transform for a known origin and format.
func (r *Registry) Transform(origin, format string) {
	if c, ok := r.transforms[origin+"|"+format]; ok {
		c.Add(1)
	}
}

// CacheCleanup counts one cache cleanup run.
func (r *Registry) CacheCleanup() { r.cleanups.Add(1) }

// Backpressure counts one request shed by a gate. Unknown reasons are dropped.
func (r *Registry) Backpressure(reason string) {
	if c, ok := r.backpress[reason]; ok {
		c.Add(1)
	}
}

// CacheError counts one cache I/O error.
func (r *Registry) CacheError() { r.cacheErrs.Add(1) }

// BeginTransform marks a transform as in flight; call the returned function when it ends.
func (r *Registry) BeginTransform() func() {
	r.inFlight.Add(1)
	return func() { r.inFlight.Add(-1) }
}

// ObserveDuration records one transform duration in seconds.
func (r *Registry) ObserveDuration(seconds float64) {
	r.durCount.Add(1)
	r.durSumNs.Add(uint64(seconds * 1e9))
	for i, b := range buckets {
		if seconds <= b {
			r.durBuckets[i].Add(1)
			break
		}
	}
}

// Write renders all metrics in Prometheus text exposition format 0.0.4.
func (r *Registry) Write(w io.Writer) {
	_, _ = fmt.Fprintln(w, "# TYPE gorklet_load_requests_total counter")
	for _, c := range caches {
		for _, s := range statuses {
			_, _ = fmt.Fprintf(w, "gorklet_load_requests_total{cache=%q,status=%q} %d\n", c, s, r.loads[c+"|"+s].Load())
		}
	}
	_, _ = fmt.Fprintln(w, "# TYPE gorklet_transforms_total counter")
	for _, o := range origins {
		for _, f := range formats {
			_, _ = fmt.Fprintf(w, "gorklet_transforms_total{origin=%q,format=%q} %d\n", o, f, r.transforms[o+"|"+f].Load())
		}
	}
	_, _ = fmt.Fprintln(w, "# TYPE gorklet_cache_cleanups_total counter")
	_, _ = fmt.Fprintf(w, "gorklet_cache_cleanups_total %d\n", r.cleanups.Load())
	_, _ = fmt.Fprintln(w, "# TYPE gorklet_cache_errors_total counter")
	_, _ = fmt.Fprintf(w, "gorklet_cache_errors_total %d\n", r.cacheErrs.Load())
	_, _ = fmt.Fprintln(w, "# TYPE gorklet_backpressure_rejections_total counter")
	for _, reason := range []string{"pending", "fetch", "transform", "budget"} {
		_, _ = fmt.Fprintf(w, "gorklet_backpressure_rejections_total{reason=%q} %d\n", reason, r.backpress[reason].Load())
	}
	_, _ = fmt.Fprintln(w, "# TYPE gorklet_in_flight_transforms gauge")
	_, _ = fmt.Fprintf(w, "gorklet_in_flight_transforms %d\n", r.inFlight.Load())

	_, _ = fmt.Fprintln(w, "# TYPE gorklet_transform_duration_seconds histogram")
	var cum uint64
	for i, b := range buckets {
		cum += r.durBuckets[i].Load()
		_, _ = fmt.Fprintf(w, "gorklet_transform_duration_seconds_bucket{le=\"%s\"} %d\n", formatFloat(b), cum)
	}
	count := r.durCount.Load()
	_, _ = fmt.Fprintf(w, "gorklet_transform_duration_seconds_bucket{le=\"+Inf\"} %d\n", count)
	_, _ = fmt.Fprintf(w, "gorklet_transform_duration_seconds_sum %s\n", formatFloat(float64(r.durSumNs.Load())/1e9))
	_, _ = fmt.Fprintf(w, "gorklet_transform_duration_seconds_count %d\n", count)
}

func formatFloat(f float64) string {
	if math.IsInf(f, 1) {
		return "+Inf"
	}
	return fmt.Sprintf("%g", f)
}
