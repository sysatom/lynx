package pages

import "testing"

func TestTokenScopeHelpers(t *testing.T) {
	if TokenScopeValue("") != "ingest" || TokenScopeLabel("") != "Ingest" || TokenScopeIsRead("") {
		t.Fatal("empty scope should be ingest")
	}
	if TokenScopeValue("ingest") != "ingest" || TokenScopeLabel("INGEST") != "Ingest" {
		t.Fatal("ingest label mismatch")
	}
	if TokenScopeValue("read-only") != "read" || TokenScopeLabel("read") != "Read-only" || !TokenScopeIsRead("READONLY") {
		t.Fatal("read scope mismatch")
	}
}
