package sign

import (
	"net/url"
	"testing"
)

// FuzzVerify checks that arbitrary input never panics, and that a query without
// its own sig key verifies once signed.
func FuzzVerify(f *testing.F) {
	secret := []byte("fuzz-secret")
	f.Add("url=a.jpg&w=10")
	f.Add("")
	f.Add("url=%zz&sig=")
	f.Fuzz(func(t *testing.T, raw string) {
		_ = Verify(secret, raw)
		sig, err := Sign(secret, raw)
		if err != nil {
			return
		}
		q, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatalf("Sign accepted unparsable query %q", raw)
		}
		if _, has := q["sig"]; has {
			return
		}
		signed := raw + "&sig=" + sig
		if raw == "" {
			signed = "sig=" + sig
		}
		if err := Verify(secret, signed); err != nil {
			t.Fatalf("signed query %q did not verify: %v", signed, err)
		}
	})
}
