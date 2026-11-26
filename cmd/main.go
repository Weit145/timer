//go:build linux

package main

import (
	"os"

	"timer/internal/ui"
)

func main() {
	os.Exit(ui.Run(os.Args))
}
