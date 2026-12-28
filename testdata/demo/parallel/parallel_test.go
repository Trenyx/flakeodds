package parallel

import (
	"fmt"
	"testing"
	"time"
)

func TestParallel(t *testing.T) {
	for _, name := range []string{"A", "B"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fmt.Println("panic: simulated by", t.Name())
			time.Sleep(time.Second)
		})
	}
}
