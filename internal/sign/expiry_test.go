package sign

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestExpiryIsEnforcedWhenPresent(t *testing.T) {
	secret := []byte("s")
	now := time.Unix(1_800_000_000, 0)
	exp := strconv.FormatInt(now.Add(time.Minute).Unix(), 10)

	base := "url=a.png&w=10&exp=" + exp
	sig, err := Sign(secret, base)
	if err != nil {
		t.Fatal(err)
	}
	signed := base + "&sig=" + sig
	if err := VerifyAt(secret, signed, now); err != nil {
		t.Fatalf("before exp: %v", err)
	}
	if err := VerifyAt(secret, signed, now.Add(2*time.Minute)); !errors.Is(err, ErrExpired) {
		t.Fatalf("after exp: got %v, want ErrExpired", err)
	}
}

func TestExpCannotBeExtended(t *testing.T) {
	secret := []byte("s")
	now := time.Unix(1_800_000_000, 0)
	sig, err := Sign(secret, "url=a.png&exp=1800000060")
	if err != nil {
		t.Fatal(err)
	}
	forged := "url=a.png&exp=1900000000&sig=" + sig
	if err := VerifyAt(secret, forged, now.Add(time.Hour)); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("changed exp: got %v, want ErrBadSignature", err)
	}
}

func TestNoExpKeepsOldBehaviour(t *testing.T) {
	secret := []byte("s")
	sig, err := Sign(secret, "url=a.png&w=10")
	if err != nil {
		t.Fatal(err)
	}
	far := time.Unix(4_000_000_000, 0)
	if err := VerifyAt(secret, "url=a.png&w=10&sig="+sig, far); err != nil {
		t.Fatalf("no exp must not expire: %v", err)
	}
}
