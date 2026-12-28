package race

import (
	"sync"
	"testing"
)

func TestR(t *testing.T) {
	n := 0
	var w sync.WaitGroup
	for i := 0; i < 2; i++ {
		w.Add(1)
		go func() { n++; w.Done() }()
	}
	w.Wait()
}
