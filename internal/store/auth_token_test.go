package store

import "testing"

func TestTokenAllowsSource(t *testing.T) {
	if !TokenAllowsSource(nil, "docker") {
		t.Fatal("empty allowlist should permit every source")
	}
	if !TokenAllowsSource([]string{}, "docker") {
		t.Fatal("empty allowlist should permit every source")
	}
	if !TokenAllowsSource([]string{"docker", "netalertx"}, "docker") {
		t.Fatal("listed source should be allowed")
	}
	if TokenAllowsSource([]string{"docker"}, "netalertx") {
		t.Fatal("unlisted source should be rejected")
	}
}

func TestNormalizeTokenSources(t *testing.T) {
	got := normalizeTokenSources([]string{" docker ", "", "netalertx", "docker"})
	if len(got) != 2 || got[0] != "docker" || got[1] != "netalertx" {
		t.Fatalf("unexpected sources: %#v", got)
	}
}
