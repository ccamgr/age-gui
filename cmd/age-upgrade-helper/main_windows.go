// The installer runs this as the installing user before replacing app files.
package main

import (
	"os"

	"age-gui/internal/shellmenu"
)

func main() {
	if len(os.Args) != 3 {
		os.Exit(1)
	}
	registered, err := shellmenu.PrepareUpgrade(os.Args[1], os.Args[2])
	if err != nil {
		os.Exit(1)
	}
	if registered {
		os.Exit(2)
	}
}
