package timing

import "testing"

// A consumer assumes the producer always runs first.
func TestReady(t *testing.T) {
	start := make(chan struct{})
	ready := make(chan struct{})
	go func() { <-start; close(ready) }()
	go func() { close(start) }()
	<-start
	select {
	case <-ready:
	default:
		t.Error("consumer ran before producer")
	}
}
