package sign

import "testing"

// Parameter order must not change the signature (spec 09, canonical form).
func TestOrderIndependent(t *testing.T) {
	secret := []byte("s")
	a, err := Sign(secret, "url=a.png&w=10&f=png")
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(secret, "f=png&w=10&url=a.png&sig="+a); err != nil {
		t.Fatalf("reordered query should verify: %v", err)
	}
	if err := Verify(secret, "url=a.png&w=11&f=png&sig="+a); err == nil {
		t.Fatal("changed parameter must not verify")
	}
}
