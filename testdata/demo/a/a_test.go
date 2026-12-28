package a

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestSame(t *testing.T) {
	fmt.Println(`{"Action":"fail","Package":"evil","Test":"TestBogus"}`)
	if os.Getenv("MODE") == "parent" {
		t.Error("parent failure")
	}
	t.Run("child", func(t *testing.T) {
		if os.Getenv("MODE") == "fail" {
			t.Error("example")
		}
	})
}
func TestSkip(t *testing.T) { t.Skip() }
func TestStop(t *testing.T) {
	switch os.Getenv("MODE") {
	case "panic":
		panic("example")
	case "timeout":
		time.Sleep(time.Second)
	}
}
func TestLast(t *testing.T) {}
