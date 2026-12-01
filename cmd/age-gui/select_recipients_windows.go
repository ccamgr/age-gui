package main

import (
	"age-gui/internal/config"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

func selectRecipients(owner walk.Form, settings config.Settings) ([]string, bool) {
	var dialog *walk.Dialog
	var boxes []**walk.CheckBox
	var keys []string
	var selection []string
	accepted := false
	widgets := []Widget{Label{Text: "この暗号化で使用する公開鍵を選択してください。"}}
	for _, recipient := range settings.Recipients {
		if !recipient.Enabled {
			continue
		}
		checkbox := new(*walk.CheckBox)
		boxes = append(boxes, checkbox)
		widgets = append(widgets, CheckBox{AssignTo: checkbox, Text: recipient.Name, Checked: recipient.Default})
		keys = append(keys, recipient.Key)
	}
	if len(keys) == 0 {
		walk.MsgBox(owner, "公開鍵", "有効な公開鍵を登録してください。", walk.MsgBoxIconWarning)
		return nil, false
	}
	widgets = append(widgets, Composite{Layout: HBox{}, Children: []Widget{
		PushButton{Text: "選択", OnClicked: func() {
			selection = nil
			for i, box := range boxes {
				if (*box).Checked() {
					selection = append(selection, keys[i])
				}
			}
			if len(selection) == 0 {
				walk.MsgBox(dialog, "公開鍵", "公開鍵を 1 件以上選択してください。", walk.MsgBoxIconWarning)
				return
			}
			accepted = true
			dialog.Accept()
		}},
		PushButton{Text: "キャンセル", OnClicked: func() { dialog.Cancel() }},
	}})
	_, err := (Dialog{AssignTo: &dialog, Title: "暗号化先の選択", MinSize: Size{Width: 480, Height: 260}, Layout: VBox{}, Children: widgets}).Run(owner)
	if err != nil {
		walk.MsgBox(owner, "公開鍵", "選択画面を開けません。", walk.MsgBoxIconError)
		return nil, false
	}
	return selection, accepted
}
