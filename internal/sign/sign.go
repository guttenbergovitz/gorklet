// Package sign implements optional HMAC-SHA256 request signing (spec 09).
package sign

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"sort"
)

// ErrBadSignature covers missing, malformed and mismatched signatures.
var ErrBadSignature = errors.New("missing or invalid signature")

// canonical returns the signed form of a raw query: sig removed, pairs
// sorted by key then value, encoded as application/x-www-form-urlencoded.
func canonical(rawQuery string) (string, string, error) {
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", "", ErrBadSignature
	}
	sig := q.Get("sig")
	q.Del("sig")
	for k := range q {
		sort.Strings(q[k])
	}
	return q.Encode(), sig, nil // url.Values.Encode sorts keys
}

// Sign returns the lowercase hex signature for a raw query.
func Sign(secret []byte, rawQuery string) (string, error) {
	c, _, err := canonical(rawQuery)
	if err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(c))
	return hex.EncodeToString(m.Sum(nil)), nil
}

// Verify checks the sig parameter of a raw query in constant time.
func Verify(secret []byte, rawQuery string) error {
	c, sig, err := canonical(rawQuery)
	if err != nil {
		return err
	}
	if len(sig) != 64 {
		return ErrBadSignature
	}
	got, err := hex.DecodeString(sig)
	if err != nil {
		return ErrBadSignature
	}
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(c))
	if !hmac.Equal(m.Sum(nil), got) {
		return ErrBadSignature
	}
	return nil
}
