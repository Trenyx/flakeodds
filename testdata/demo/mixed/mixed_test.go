package mixed

import (
	"fmt"
	"testing"
)

func Example() {
	fmt.Println("ok")
	// Output: ok
}
func FuzzEcho(f *testing.F) { f.Add("hello"); f.Fuzz(func(t *testing.T, s string) {}) }
func TestParallel(t *testing.T) {
	ready := make(chan struct{})
	done := make(chan struct{})
	t.Run("left", func(t *testing.T) {
		t.Parallel()
		for i := 0; i < 8; i++ {
			t.Log("preparing a long list of orders in the store")
		}
		close(ready)
		<-done
		t.Error("got 3 orders, want 4")
	})
	t.Run("right", func(t *testing.T) { t.Parallel(); <-ready; t.Log("other store"); close(done) })
}
