package metrics_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestAPIMetrics(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "API Metrics Suite")
}
