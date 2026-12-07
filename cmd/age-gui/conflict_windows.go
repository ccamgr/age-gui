package main

import (
	"os"
	"path/filepath"
	"strings"

	"age-gui/internal/job"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

// resolveConflicts handles known collisions; publication still performs its
// own atomic no-overwrite check to catch concurrent changes.
func resolveConflicts(owner walk.Form, items []job.Item) bool {
	reserved := make(map[string]bool)
	skipAll := false
	for i := range items {
		for {
			name := strings.ToLower(filepath.Clean(items[i].Output))
			_, err := os.Lstat(items[i].Output)
			if os.IsNotExist(err) && !reserved[name] {
				reserved[name] = true
				break
			}
			if err != nil && !os.IsNotExist(err) {
				break
			} // The worker reports the error.
			choice := 4
			if !skipAll {
				choice = conflictDialog(owner, items[i].Output)
			}
			switch choice {
			case 1:
				items[i].Skip = true
			case 4:
				skipAll = true
				items[i].Skip = true
			case 2:
				dlg := new(walk.FileDialog)
				dlg.Title = "別の出力名を選択"
				dlg.FilePath = items[i].Output
				ok, err := dlg.ShowSave(owner)
				if err != nil || !ok {
					return false
				}
				items[i].Output = dlg.FilePath
				continue
			default:
				return false
			}
			break
		}
	}
	return true
}

func conflictDialog(owner walk.Form, path string) int {
	var dlg *walk.Dialog
	choice := 0
	_, err := (Dialog{AssignTo: &dlg, Title: "出力先の競合", MinSize: Size{Width: 520, Height: 200}, Layout: VBox{}, Children: []Widget{
		Label{Text: "出力先が既に存在するか、他の対象と重複しています。"},
		LineEdit{Text: path, ReadOnly: true},
		Composite{Layout: HBox{}, Children: []Widget{
			PushButton{Text: "スキップ", OnClicked: func() { choice = 1; dlg.Accept() }},
			PushButton{Text: "残りもスキップ", OnClicked: func() { choice = 4; dlg.Accept() }},
			PushButton{Text: "別名を指定", OnClicked: func() { choice = 2; dlg.Accept() }},
			PushButton{Text: "処理を中止", OnClicked: func() { dlg.Cancel() }},
		}},
	}}).Run(owner)
	if err != nil {
		return 0
	}
	return choice
}
