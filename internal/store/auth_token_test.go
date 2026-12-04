package store

import "testing"

func TestNormalizeAPITokenScope(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", APITokenScopeIngest, false},
		{" ingest ", APITokenScopeIngest, false},
		{"INGEST", APITokenScopeIngest, false},
		{"read", APITokenScopeRead, false},
		{"Read-only", APITokenScopeRead, false},
		{"READONLY", APITokenScopeRead, false},
		{"write", "", true},
		{"admin", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeAPITokenScope(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("NormalizeAPITokenScope(%q) err=nil, want error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeAPITokenScope(%q) err=%v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeAPITokenScope(%q)=%q, want %q", tc.in, got, tc.want)
		}
	}
	if !IsIngestAPIToken("") || !IsIngestAPIToken("ingest") || IsIngestAPIToken("read") {
		t.Fatal("IsIngestAPIToken mismatch")
	}
	if !IsReadAPIToken("read") || !IsReadAPIToken("read-only") || IsReadAPIToken("ingest") || IsReadAPIToken("write") {
		t.Fatal("IsReadAPIToken mismatch")
	}
}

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
