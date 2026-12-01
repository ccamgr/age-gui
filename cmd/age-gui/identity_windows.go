package main

import (
	"strings"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

// promptIdentity returns a transient identity and never saves the file path.
func promptIdentity(owner walk.Form) ([]byte, string, bool) {
	var dlg *walk.Dialog
	var secret, path *walk.LineEdit
	var identity []byte
	var identityFile string
	accepted := false
	_, err := (Dialog{AssignTo: &dlg, Title: "復号鍵", MinSize: Size{Width: 540, Height: 220}, Layout: VBox{}, Children: []Widget{
		Label{Text: "秘密鍵を入力するか、identity ファイルを指定してください。"},
		LineEdit{AssignTo: &secret, PasswordMode: true},
		Label{Text: "identity ファイル（保護されている場合は表示されるコンソールにパスフレーズを入力）"},
		Composite{Layout: HBox{}, Children: []Widget{
			LineEdit{AssignTo: &path, ReadOnly: true},
			PushButton{Text: "参照", OnClicked: func() {
				f := new(walk.FileDialog)
				f.Title = "identity ファイル"
				if ok, err := f.ShowOpen(dlg); err == nil && ok {
					_ = path.SetText(f.FilePath)
				}
			}},
			PushButton{Text: "解除", OnClicked: func() { _ = path.SetText("") }},
		}},
		Composite{Layout: HBox{}, Children: []Widget{
			PushButton{Text: "復号", OnClicked: func() {
				value := strings.TrimSpace(secret.Text())
				identityFile = path.Text()
				if (value == "") == (identityFile == "") {
					walk.MsgBox(dlg, "復号鍵", "秘密鍵またはファイルのどちらか一方を指定してください。", walk.MsgBoxIconWarning)
					return
				}
				if value != "" {
					identity = append([]byte(value), '\n')
				}
				_ = secret.SetText("")
				accepted = true
				dlg.Accept()
			}},
			PushButton{Text: "キャンセル", OnClicked: func() { _ = secret.SetText(""); dlg.Cancel() }},
		}},
	}}).Run(owner)
	if err != nil {
		walk.MsgBox(owner, "復号鍵", "入力画面を開けません。", walk.MsgBoxIconError)
		return nil, "", false
	}
	return identity, identityFile, accepted
}
