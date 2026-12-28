package order

import "testing"

var dirty bool

func TestWrite(t *testing.T) { dirty = true }
func TestRead(t *testing.T) {
	if dirty {
		t.Fatal("unexpected write")
	}
}
