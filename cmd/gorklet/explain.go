package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/plan"
	"github.com/guttenbergovitz/gorklet/internal/sign"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// rawQuery accepts "/load?x=y", "?x=y" or "x=y".
func rawQuery(s string) string {
	if i := strings.IndexByte(s, '?'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// runExplain prints how a /load query would be handled. It reads no source
// file and makes no network calls, so it does not confirm that the file exists.
// Exit 0 when the request would be served, 1 when it would be denied.
func runExplain(args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: gorklet explain '<query>' [config]")
		return 2
	}
	cfg, err := config.Load(configPath(argOr(args, 1)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		return 1
	}
	raw := rawQuery(args[0])
	fmt.Printf("query:   %s\n", raw)

	denied := false
	if cfg.Server.SigningSecret != "" {
		if serr := sign.Verify([]byte(cfg.Server.SigningSecret), raw); serr != nil {
			fmt.Printf("sign:    DENY (%v) -> 401\n", serr)
			denied = true
		} else {
			fmt.Println("sign:    ok")
		}
	} else {
		fmt.Println("sign:    not required")
	}

	q, err := url.ParseQuery(raw)
	if err != nil {
		fmt.Printf("parse:   DENY (%v) -> 400\n", err)
		return 1
	}
	// Explain has no Accept header; with negotiation on and no f, it reports the default.
	p, err := plan.Resolve(cfg, q, "")
	if err != nil {
		fmt.Printf("plan:    DENY (%v) -> %d\n", err, deniedStatus(err))
		return 1
	}
	if p.Preset != "" {
		fmt.Printf("preset:  %s\n", p.Preset)
	}
	fmt.Printf("origin:  %s, source %q (%s; nothing fetched)\n", p.Origin, p.Source, sourceCheck(p.Origin))
	fmt.Printf("format:  %s", p.Spec.Format)
	if p.Negotiated {
		fmt.Print(" (negotiated from Accept)")
	} else if q.Get("f") == "" && cfg.Server.AcceptNegotiation {
		fmt.Print(" (default; Accept negotiation applies to real requests)")
	}
	fmt.Println()
	fmt.Printf("size:    w=%d h=%d (0 = unset)\n", p.Spec.W, p.Spec.H)
	fmt.Printf("quality: %d\n", p.Spec.Q)
	filter := p.Spec.Filter
	if filter == "" {
		filter = "auto (catmullrom up, lanczos down)"
	}
	fmt.Printf("filter:  %s\n", filter)
	fmt.Printf("canon:   %s\n", p.Spec.Canonical())
	fmt.Printf("key:     %s\n", p.Key)
	if denied {
		return 1
	}
	fmt.Println("result:  ALLOW")
	return 0
}

// sourceCheck says what explain checked for the source, without doing any I/O.
func sourceCheck(origin string) string {
	switch origin {
	case plan.OriginHTTP:
		return "URL checked, no DNS lookup"
	case plan.OriginS3:
		return "key checked lexically, nothing requested"
	}
	return "path checked lexically, file not read"
}

func deniedStatus(err error) int {
	switch {
	case errors.Is(err, plan.ErrRemoteDisabled), errors.Is(err, plan.ErrLocalDisabled), errors.Is(err, plan.ErrS3Disabled), errors.Is(err, plan.ErrForbidden):
		return 403
	case errors.Is(err, spec.ErrInvalid):
		return 400
	}
	return 400
}

func argOr(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// runSign prints the signature for a raw query.
func runSign(args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: gorklet sign '<raw query>' [config]")
		return 2
	}
	cfg, err := config.Load(configPath(argOr(args, 1)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		return 1
	}
	if cfg.Server.SigningSecret == "" {
		fmt.Fprintln(os.Stderr, "no signing secret: set server.signing_secret or GORKLET_SIGNING_SECRET")
		return 2
	}
	sig, err := sign.Sign([]byte(cfg.Server.SigningSecret), rawQuery(args[0]))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(sig)
	return 0
}
