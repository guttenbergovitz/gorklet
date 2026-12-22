package plan

import (
	"bufio"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/origin"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// TestMurkletGolden checks that canonical forms and cache paths match rows
// produced by `murklet explain` (testdata/murklet_golden.tsv). Columns:
// query, decision, canonical, cache path. Regenerate by running murklet explain.
func TestMurkletGolden(t *testing.T) {
	cfg := config.Default()
	// Watermark names declared in the murklet config that produced the golden rows.
	cfg.Watermarks = map[string]string{"brand": "brand.png", "logo-1": "logo-1.png"}
	runGolden(t, "testdata/murklet_golden.tsv", cfg)
}

// TestMurkletPresetsGolden runs the same comparison against the shared presets
// fixture, which murklet explain also reads.
func TestMurkletPresetsGolden(t *testing.T) {
	runGolden(t, "testdata/murklet_presets_golden.tsv", loadFixture(t, "testdata/murklet-presets.toml"))
}

// TestMurkletPolicyGolden checks origin policy decisions (allowed formats,
// dimension cap, default watermark) against murklet explain.
func TestMurkletPolicyGolden(t *testing.T) {
	runGolden(t, "testdata/murklet_policy_golden.tsv", loadFixture(t, "testdata/murklet-policy.toml"))
}

// TestMurkletHTTPGolden checks the remote origin: allowlist, IP-literal rules,
// credentials, and the source-based origin choice, against murklet explain.
func TestMurkletHTTPGolden(t *testing.T) {
	runGolden(t, "testdata/murklet_http_golden.tsv", loadFixture(t, "testdata/murklet-http.toml"))
}

// TestMurkletS3Golden checks s3:// source handling and key validation against murklet explain.
func TestMurkletS3Golden(t *testing.T) {
	runGolden(t, "testdata/murklet_s3_golden.tsv", loadFixture(t, "testdata/murklet-s3.toml"))
}

// TestMurkletPresetsOnlyGolden checks presets_only and the preset allowlist.
func TestMurkletPresetsOnlyGolden(t *testing.T) {
	runGolden(t, "testdata/murklet_presets_only_golden.tsv", loadFixture(t, "testdata/murklet-presets-only.toml"))
}

func loadFixture(t *testing.T, file string) config.Config {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func runGolden(t *testing.T, file string, cfg config.Config) {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	rows := 0
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) != 4 {
			t.Fatalf("bad row: %q", sc.Text())
		}
		query, decision, canon, path := cols[0], cols[1], cols[2], cols[3]
		q, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		p, err := Resolve(cfg, q, "")
		if strings.HasPrefix(decision, "DENIED") {
			// The decision column carries murklet's HTTP status for the denial.
			want, convErr := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(decision, "DENIED")))
			if convErr != nil {
				t.Fatalf("%s: bad denial status in %q", query, decision)
			}
			if err == nil {
				t.Errorf("%s: murklet denies (%d), gorklet allows", query, want)
				continue
			}
			if got := denialStatus(err); got != want {
				t.Errorf("%s: murklet denies with %d, gorklet with %d (%v)", query, want, got, err)
			}
			continue
		}
		if decision != "ALLOWED" {
			t.Fatalf("%s: unknown decision %q", query, decision)
		}
		if err != nil {
			t.Errorf("%s: gorklet denies: %v", query, err)
			continue
		}
		if got := p.Spec.Canonical(); got != canon {
			t.Errorf("%s:\n  canonical got  %s\n  canonical want %s", query, got, canon)
		}
		if got := p.Key.ShardDir() + "/" + p.Key.FileName(); got != path {
			t.Errorf("%s:\n  path got  %s\n  path want %s", query, got, path)
		}
		rows++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if rows == 0 {
		t.Fatal("no rows checked")
	}
}

// denialStatus maps a gorklet refusal to the HTTP status the server returns for
// it, using the same classes as the server's transformStatus. It returns 0 for
// an error that no class covers.
func denialStatus(err error) int {
	switch {
	case errors.Is(err, ErrForbidden), errors.Is(err, origin.ErrHostNotAllowed),
		errors.Is(err, origin.ErrForbiddenIP), errors.Is(err, origin.ErrPathEscape),
		errors.Is(err, origin.ErrNotRegular):
		return 403
	case errors.Is(err, spec.ErrInvalid), errors.Is(err, origin.ErrInvalidPath):
		return 400
	}
	return 0
}
