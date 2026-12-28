package exit

import (
	"log"
	"os"
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	code := m.Run()
	if os.Getenv("MODE") == "main" {
		os.Exit(4)
	}
	os.Exit(code)
}
func TestExit(t *testing.T) {
	switch os.Getenv("MODE") {
	case "exit":
		os.Exit(3)
	case "quit":
		syscall.Exit(0)
	case "fatal":
		log.Fatal("connection closed")
	}
}
