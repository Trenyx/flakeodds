package markers

import (
	"fmt"
	"testing"
)

func TestPrint(t *testing.T) {
	fmt.Println("panic: simulated")
}
func TestTimeout(t *testing.T) {
	fmt.Println("panic: test timed out after 1s")
}
func TestRace(t *testing.T) {
	fmt.Println("WARNING: DATA RACE")
}
func TestCache(t *testing.T) {
	fmt.Println("ok  \tdemo/markers\t(cached)")
}

func TestFail(t *testing.T) {
	t.Log("before")
	t.Error("marked failure")
	for i := 0; i < 6; i++ {
		t.Log("noise")
	}
}
