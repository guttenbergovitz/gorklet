package plan

import (
	"bufio"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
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
	data, err := os.ReadFile("testdata/murklet-presets.toml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	runGolden(t, "testdata/murklet_presets_golden.tsv", cfg)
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
		if decision != "ALLOWED" {
			if err == nil {
				t.Errorf("%s: murklet denies, gorklet allows", query)
			}
			continue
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
