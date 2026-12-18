package listfilter_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestListFilter(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "core list filter")
}
