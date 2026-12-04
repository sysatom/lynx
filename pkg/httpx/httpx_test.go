package httpx

import (
	"strings"
	"testing"
	"time"
)

func TestReadLimited_CapsBody(t *testing.T) {
	r := strings.NewReader(strings.Repeat("a", 100))
	got, err := ReadLimited(r, 8)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "aaaaaaaa" {
		t.Fatalf("got %q", got)
	}
}

func TestReadLimited_DefaultCap(t *testing.T) {
	got, err := ReadLimited(strings.NewReader("ok"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ok" {
		t.Fatalf("got %q", got)
	}
}

func TestClient_UsesSharedTransport(t *testing.T) {
	a := Client(time.Second)
	b := Client(2 * time.Second)
	if a.Transport != Transport() || b.Transport != Transport() {
		t.Fatal("clients should share Transport")
	}
	if a.Timeout != time.Second || b.Timeout != 2*time.Second {
		t.Fatal("timeouts should be independent")
	}
}

func TestResty_Constructs(t *testing.T) {
	c := Resty(3*time.Second, 1024)
	if c == nil {
		t.Fatal("nil client")
	}
	if !c.IsDisableWarn() {
		t.Fatal("LAN HTTP credentials should not emit resty's HTTPS warning")
	}
}
