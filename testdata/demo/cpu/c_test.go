package cpu

import (
	"runtime"
	"testing"
)

func TestC(t *testing.T) {
	if runtime.GOMAXPROCS(0) == 4 {
		t.Fatal("four")
	}
}
func BenchmarkB(b *testing.B) { b.Fatal("bench broke") }
