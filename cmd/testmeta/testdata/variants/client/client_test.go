package client

import (
	"testing"

	"github.com/tolmachov/testmeta/cmd/testmeta/testdata/variants/base"
)

func TestClient(t *testing.T) {
	t.Attr("feature", base.Name)
}
