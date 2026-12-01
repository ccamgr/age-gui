package main

import (
	"fmt"
	"strings"

	"age-gui/internal/job"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

func confirmDeletion(owner walk.Form, candidates []job.Result, permanent bool) bool {
	var dlg *walk.Dialog
	accepted := false
	lines := make([]string, len(candidates))
	for i, result := range candidates {
		lines[i] = result.Item.Input
	}
	title, message, button := "ごみ箱移動の確認", "ごみ箱から復元すると、元の名前に復元用の末尾が付きます。", "ごみ箱へ移動"
	if permanent {
		title, message, button = "完全削除の確認", "完全削除します。ごみ箱には入りません。", "完全削除する"
	}
	_, err := (Dialog{AssignTo: &dlg, Title: title, MinSize: Size{Width: 600, Height: 360}, Layout: VBox{}, Children: []Widget{
		Label{Text: fmt.Sprintf("処理に成功した %d 件が対象です。%s", len(candidates), message)},
		TextEdit{Text: strings.Join(lines, "\r\n"), ReadOnly: true},
		Composite{Layout: HBox{}, Children: []Widget{
			PushButton{Text: button, OnClicked: func() { accepted = true; dlg.Accept() }},
			PushButton{Text: "削除しない", OnClicked: func() { dlg.Cancel() }},
		}},
	}}).Run(owner)
	return err == nil && accepted
}
