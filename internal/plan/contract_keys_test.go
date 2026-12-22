package plan

import (
	"os"
	"strings"
	"testing"
)

// Every query key the plan accepts must be documented in contracts/openapi.yaml, so
// the contract cannot drift behind the code again. The check reads the file as text: the
// parameter lines use the flow form { name: <key>, ... }.
func TestEveryAcceptedQueryKeyIsInTheContract(t *testing.T) {
	raw, err := os.ReadFile("../../contracts/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	keys := append([]string{"url", "preset", "sig", "exp"}, transformKeys...)
	for _, k := range keys {
		if !strings.Contains(doc, "name: "+k+",") {
			t.Errorf("query key %q is accepted by the code but missing from contracts/openapi.yaml", k)
		}
	}
}
