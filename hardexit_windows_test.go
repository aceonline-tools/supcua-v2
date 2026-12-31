//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"testing"
)

func TestHardExitHelper(t *testing.T) {
	v := os.Getenv("SUPCUA_HARDEXIT_CODE")
	if v == "" {
		t.Skip("helper process only")
	}
	code, _ := strconv.Atoi(v)
	hardExit(code)
}

func TestHardExitKeepsTheExitCode(t *testing.T) {
	for _, want := range []int{0, 1, 5} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHardExitHelper$")
		cmd.Env = append(os.Environ(), "SUPCUA_HARDEXIT_CODE="+strconv.Itoa(want))
		err := cmd.Run()
		got := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			got = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("exit code %d, want %d", got, want)
		}
	}
}
