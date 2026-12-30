package base_test

import (
	"testing"

	"github.com/tolmachov/testmeta/cmd/testmeta/testdata/variants/base"
)

func TestExternal(t *testing.T) {
	t.Attr("title", base.TestTitle)
}
