// The installer runs this as the installing user before replacing app files.
package main

import (
	"os"

	"age-gui/internal/shellmenu"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func main() {
	if len(os.Args) != 3 {
		os.Exit(1)
	}
	registered, err := shellmenu.PrepareUpgrade(os.Args[1], os.Args[2])
	if err != nil {
		message, _ := windows.UTF16PtrFromString("既存の右クリックメニューを解除できませんでした。\n\n" + err.Error())
		title, _ := windows.UTF16PtrFromString("age GUI インストール")
		win.MessageBox(0, message, title, win.MB_OK|win.MB_ICONERROR)
		os.Exit(1)
	}
	if registered {
		os.Exit(2)
	}
}
