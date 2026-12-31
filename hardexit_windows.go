//go:build windows

package main

import "os"

func hardExit(code int) { os.Exit(code) }
