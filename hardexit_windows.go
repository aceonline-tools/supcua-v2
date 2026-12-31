//go:build windows

package main

import (
	"log"
	"os"

	"golang.org/x/sys/windows"
)

// hardExit ends the process with TerminateProcess: os.Exit runs ExitProcess, whose DLL detach
// phase can block after every other thread (the exit watchdog included) was stopped.
func hardExit(code int) {
	if err := windows.TerminateProcess(windows.CurrentProcess(), uint32(code)); err != nil {
		log.Printf("TerminateProcess: %v", err)
	}
	os.Exit(code)
}
