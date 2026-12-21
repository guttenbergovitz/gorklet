// Package policytest runs declarative, offline policy suites (`gorklet
// test-policy`). Each [[case]] evaluates a /load request through plan.Resolve
// and checks the decision and any resolved values. Nothing is fetched or
// transformed, so the suite is safe to run in CI.
//
// The suite format matches murklet's policy-tests.toml, so one file can drive
// both servers.
package policytest

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/plan"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Case is one [[case]] entry. Unknown keys are rejected.
type Case struct {
	Name           string  `toml:"name"`
	Request        string  `toml:"request"`
	Accept         *string `toml:"accept"`
	Expect         string  `toml:"expect"` // "allow" or "deny"
	Origin         *string `toml:"origin"`
	Preset         *string `toml:"preset"`
	Format         *string `toml:"format"`
	Width          *int    `toml:"width"`
	Height         *int    `toml:"height"`
	Watermark      *string `toml:"watermark"`
	VaryAccept     *bool   `toml:"vary_accept"`
	ReasonContains *string `toml:"reason_contains"`
}

// Suite is a parsed test file.
type Suite struct {
	Cases []Case `toml:"case"`
}

// Outcome is the result of one case.
type Outcome struct {
	Name     string
	Failures []string
}

// Passed reports whether every assertion held.
func (o Outcome) Passed() bool { return len(o.Failures) == 0 }

// Report is the result of a whole suite.
type Report struct {
	Outcomes []Outcome
}

// Passed counts passing cases.
func (r Report) Passed() int {
	n := 0
	for _, o := range r.Outcomes {
		if o.Passed() {
			n++
		}
	}
	return n
}

// AllPassed reports whether every case passed.
func (r Report) AllPassed() bool { return r.Passed() == len(r.Outcomes) }

// String prints PASS/FAIL per case, with failure reasons, and a summary line.
func (r Report) String() string {
	var b strings.Builder
	for _, o := range r.Outcomes {
		if o.Passed() {
			fmt.Fprintf(&b, "PASS  %s\n", o.Name)
			continue
		}
		fmt.Fprintf(&b, "FAIL  %s\n", o.Name)
		for _, f := range o.Failures {
			fmt.Fprintf(&b, "      - %s\n", f)
		}
	}
	fmt.Fprintf(&b, "\nSummary: %d passed, %d failed (total %d)\n",
		r.Passed(), len(r.Outcomes)-r.Passed(), len(r.Outcomes))
	return b.String()
}

// Parse reads and validates a suite. It fails on unknown keys, an empty suite,
// a missing name or request, an unknown expect, or an unknown format.
func Parse(data []byte) (Suite, error) {
	dec := toml.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	var s Suite
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("parse suite: %w", err)
	}
	if len(s.Cases) == 0 {
		return s, errors.New("suite must declare at least one [[case]]")
	}
	for i, c := range s.Cases {
		switch {
		case strings.TrimSpace(c.Name) == "":
			return s, fmt.Errorf("case #%d must have a non-empty name", i)
		case strings.TrimSpace(c.Request) == "":
			return s, fmt.Errorf("case '%s' must have a non-empty request", c.Name)
		case c.Expect != "allow" && c.Expect != "deny":
			return s, fmt.Errorf("case '%s': expect must be \"allow\" or \"deny\", got %q", c.Name, c.Expect)
		}
		if c.Format != nil {
			if _, err := spec.ParseFormat(*c.Format); err != nil {
				return s, fmt.Errorf("case '%s': %w", c.Name, err)
			}
		}
	}
	return s, nil
}

// Load reads a suite from disk.
func Load(path string) (Suite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Suite{}, err
	}
	return Parse(data)
}

// Run evaluates every case against cfg.
func Run(cfg config.Config, s Suite) Report {
	r := Report{Outcomes: make([]Outcome, 0, len(s.Cases))}
	for _, c := range s.Cases {
		r.Outcomes = append(r.Outcomes, evaluate(cfg, c))
	}
	return r
}

func evaluate(cfg config.Config, c Case) Outcome {
	o := Outcome{Name: c.Name}
	fail := func(format string, args ...any) {
		o.Failures = append(o.Failures, fmt.Sprintf(format, args...))
	}

	accept := ""
	if c.Accept != nil {
		accept = *c.Accept
	}
	q := queryOf(c.Request)
	p, err := plan.Resolve(cfg, q, accept)

	if c.Expect == "deny" {
		if err == nil {
			fail("expected DENY, but request was ALLOWED (origin=%s, format=%s)", p.Origin, p.Spec.Format)
			return o
		}
		if c.ReasonContains != nil && !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(*c.ReasonContains)) {
			fail("expected denial reason to contain '%s', got '%s'", *c.ReasonContains, err)
		}
		return o
	}

	if err != nil {
		fail("expected ALLOW, but request was DENIED: %s", err)
		return o
	}
	if c.Origin != nil && p.Origin != *c.Origin {
		fail("expected origin '%s', got '%s'", *c.Origin, p.Origin)
	}
	if c.Preset != nil && p.Preset != *c.Preset {
		fail("expected preset '%s', got '%s'", *c.Preset, orNone(p.Preset))
	}
	if c.Format != nil {
		want, _ := spec.ParseFormat(*c.Format)
		if p.Spec.Format != want {
			fail("expected format '%s', got '%s'", want, p.Spec.Format)
		}
	}
	if c.Width != nil && p.Spec.W != *c.Width {
		fail("expected width %d, got %d", *c.Width, p.Spec.W)
	}
	if c.Height != nil && p.Spec.H != *c.Height {
		fail("expected height %d, got %d", *c.Height, p.Spec.H)
	}
	if c.Watermark != nil {
		got := ""
		if p.Spec.Watermark != nil {
			got = p.Spec.Watermark.Name
		}
		if got != *c.Watermark {
			fail("expected watermark '%s', got '%s'", *c.Watermark, orNone(got))
		}
	}
	if c.VaryAccept != nil && p.Negotiated != *c.VaryAccept {
		fail("expected vary_accept=%t, got %t", *c.VaryAccept, p.Negotiated)
	}
	return o
}

// queryOf accepts "/load?x=y", "?x=y" or "x=y", as explain does.
func queryOf(s string) url.Values {
	raw := s
	if i := strings.IndexByte(s, '?'); i >= 0 {
		raw = s[i+1:]
	}
	q, err := url.ParseQuery(raw)
	if err != nil {
		return url.Values{}
	}
	return q
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
