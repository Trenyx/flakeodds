//go:build go1.25

package attr

import "testing"

func TestAttr(t *testing.T) { t.Attr("owner", "me") }
