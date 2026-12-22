package transform

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Real photographs (CC0, see testdata/photos/ATTRIBUTION.md). The golden digests
// guard our own pipeline on realistic content. They are not a murklet comparison.
func TestPhotoPixelsMatchGolden(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "photos", "*.jpg"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no photos: %v", err)
	}
	sort.Strings(files)
	got := make(map[string]string, len(files))
	for _, f := range files {
		raw, rerr := os.ReadFile(f)
		if rerr != nil {
			t.Fatal(rerr)
		}
		src, derr := Decode(raw, corpusLimits)
		if derr != nil {
			t.Fatalf("%s: %v", f, derr)
		}
		res, perr := Process(src, spec.Spec{Format: spec.PNG, W: 200}, nil, corpusLimits)
		if perr != nil {
			t.Fatalf("%s: %v", f, perr)
		}
		name := strings.TrimSuffix(filepath.Base(f), ".jpg")
		got[name] = pixelDigest(t, res.Bytes)
	}

	path := filepath.Join("testdata", "golden_photos.txt")
	if *update {
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		sort.Strings(names)
		var b strings.Builder
		for _, n := range names {
			fmt.Fprintf(&b, "%s %s\n", n, got[n])
		}
		if werr := os.WriteFile(path, []byte(b.String()), 0o644); werr != nil {
			t.Fatal(werr)
		}
		return
	}
	raw, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatalf("read golden (run with -update to create): %v", rerr)
	}
	want := make(map[string]string)
	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		name, digest, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("bad golden line %q", line)
		}
		want[name] = digest
	}
	for n, d := range got {
		if want[n] != d {
			t.Errorf("%s: pixels changed\n  want %s\n  got  %s", n, want[n], d)
		}
	}
}
