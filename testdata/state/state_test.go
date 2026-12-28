package state

import "testing"

var seen bool

func TestOnce(t *testing.T) {
	if seen {
		t.Error("already visited")
	}
	seen = true
}
