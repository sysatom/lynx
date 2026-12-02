//go:build integration

// Package specs provides Ginkgo BDD acceptance tests for Lynx.
// These tests require Docker to be running (or LYNX_BDD_BASE_URL pointing
// at an already-running stack backed by a fresh, empty database).
package specs

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sysatom/lynx/pkg/flog"
)

func TestSpecs_AcceptanceSuite_Behavior(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Lynx Acceptance Suite")
}

var _ = BeforeSuite(func() {
	flog.Init(flog.Config{Level: "info"})
	e, err := startBDDEnv()
	Expect(err).NotTo(HaveOccurred(), "BDD environment failed to start")
	shared = e
})

var _ = AfterSuite(func() {
	if shared != nil {
		shared.close()
	}
})
