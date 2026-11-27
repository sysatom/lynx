package specs

import (
	"os"
	"testing"
)

// TestIngest_ProjectsEvent_Behavior documents the ingest → Event projection path.
// Full BDD with Docker arrives later; without LYNX_BDD=1 this package stays green via Skip.
func TestIngest_ProjectsEvent_Behavior(t *testing.T) {
	if os.Getenv("LYNX_BDD") != "1" {
		t.Skip("SkipUnlessIntegration: set LYNX_BDD=1 to run (requires Docker)")
	}
	t.Log("placeholder: when LYNX_BDD=1, assert ingest projects a RawEvent to an Event")
}
