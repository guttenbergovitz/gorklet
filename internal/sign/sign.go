// Package sign implements optional HMAC-SHA256 request signing (spec 09).
package sign

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"time"
)

// ErrBadSignature covers missing, malformed and mismatched signatures.
var ErrBadSignature = errors.New("missing or invalid signature")

// ErrExpired reports a signature whose exp parameter is in the past.
var ErrExpired = errors.New("signature expired")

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

// Verify checks the sig parameter of a raw query in constant time, at the current time.
func Verify(secret []byte, rawQuery string) error {
	return VerifyAt(secret, rawQuery, time.Now())
}

// VerifyAt is Verify at a given time. When the query has an exp parameter (Unix
// seconds), a request after exp is refused with ErrExpired. exp is part of the
// signed query, so it cannot be changed without invalidating the signature.
// A query without exp is accepted as before.
func VerifyAt(secret []byte, rawQuery string, now time.Time) error {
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
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return ErrBadSignature
	}
	if raw, ok := q["exp"]; ok {
		exp, perr := strconv.ParseInt(raw[0], 10, 64)
		if perr != nil {
			return ErrBadSignature
		}
		if now.Unix() > exp {
			return ErrExpired
		}
	}
	return nil
}
