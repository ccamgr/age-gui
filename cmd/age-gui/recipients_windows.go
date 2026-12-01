package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"age-gui/internal/config"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

func manageRecipients(owner walk.Form) {
	path, err := config.Path()
	if err != nil {
		walk.MsgBox(owner, "設定", "設定フォルダを開けません。", walk.MsgBoxIconError)
		return
	}
	s, err := config.Load(path)
	if err != nil {
		walk.MsgBox(owner, "設定", "設定を読み込めません。", walk.MsgBoxIconError)
		return
	}
	var dlg *walk.Dialog
	var list *walk.ListBox
	var name, key, description *walk.LineEdit
	var enabled, defaultKey *walk.CheckBox
	refresh := func() {
		labels := make([]string, len(s.Recipients))
		for i, r := range s.Recipients {
			labels[i] = r.Name
			if r.Default {
				labels[i] += " （既定）"
			}
			if !r.Enabled {
				labels[i] += " （無効）"
			}
		}
		_ = list.SetModel(labels)
	}
	clear := func() {
		_ = name.SetText("")
		_ = key.SetText("")
		_ = description.SetText("")
		enabled.SetChecked(true)
		defaultKey.SetChecked(false)
		_ = list.SetCurrentIndex(-1)
	}
	move := func(delta int) {
		i := list.CurrentIndex()
		j := i + delta
		if i < 0 || i >= len(s.Recipients) || j < 0 || j >= len(s.Recipients) {
			return
		}
		candidate := config.Settings{Version: 1, Recipients: append([]config.Recipient(nil), s.Recipients...)}
		candidate.Recipients[i], candidate.Recipients[j] = candidate.Recipients[j], candidate.Recipients[i]
		if err := config.Save(path, candidate); err != nil {
			walk.MsgBox(dlg, "設定", "並び順を保存できません。", walk.MsgBoxIconError)
			return
		}
		s = candidate
		refresh()
		_ = list.SetCurrentIndex(j)
	}
	save := func() {
		r := config.Recipient{Name: strings.TrimSpace(name.Text()), Key: strings.TrimSpace(key.Text()), Description: description.Text(), Enabled: enabled.Checked(), Default: defaultKey.Checked()}
		candidate := config.Settings{Version: 1, Recipients: append([]config.Recipient(nil), s.Recipients...)}
		i := list.CurrentIndex()
		if i < 0 {
			candidate.Recipients = append(candidate.Recipients, r)
		} else {
			candidate.Recipients[i] = r
		}
		if err := candidate.Validate(); err != nil {
			walk.MsgBox(dlg, "公開鍵", "名前、鍵、重複、有効・既定の設定を確認してください。", walk.MsgBoxIconWarning)
			return
		}
		exe, err := os.Executable()
		if err != nil {
			walk.MsgBox(dlg, "公開鍵", "age の場所を取得できません。", walk.MsgBoxIconError)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := config.CheckRecipient(ctx, filepath.Join(filepath.Dir(exe), "age.exe"), r.Key); err != nil {
			walk.MsgBox(dlg, "公開鍵", "鍵を検証できません。鍵と同梱 age の状態を確認してください。", walk.MsgBoxIconError)
			return
		}
		if err := config.Save(path, candidate); err != nil {
			walk.MsgBox(dlg, "設定", "公開鍵を保存できません。", walk.MsgBoxIconError)
			return
		}
		s = candidate
		refresh()
		clear()
	}
	dialog := Dialog{AssignTo: &dlg, Title: "公開鍵の管理", MinSize: Size{Width: 600, Height: 500}, Layout: VBox{}, Children: []Widget{
		ListBox{AssignTo: &list, OnCurrentIndexChanged: func() {
			i := list.CurrentIndex()
			if i < 0 || i >= len(s.Recipients) {
				return
			}
			r := s.Recipients[i]
			_ = name.SetText(r.Name)
			_ = key.SetText(r.Key)
			_ = description.SetText(r.Description)
			enabled.SetChecked(r.Enabled)
			defaultKey.SetChecked(r.Default)
		}},
		Label{Text: "表示名"}, LineEdit{AssignTo: &name},
		Label{Text: "公開鍵"}, LineEdit{AssignTo: &key},
		Label{Text: "説明"}, LineEdit{AssignTo: &description},
		CheckBox{AssignTo: &enabled, Text: "有効", Checked: true}, CheckBox{AssignTo: &defaultKey, Text: "既定の暗号化先"},
		Composite{Layout: HBox{}, Children: []Widget{
			PushButton{Text: "新規", OnClicked: clear},
			PushButton{Text: "保存", OnClicked: save},
			PushButton{Text: "上へ", OnClicked: func() { move(-1) }},
			PushButton{Text: "下へ", OnClicked: func() { move(1) }},
			PushButton{Text: "削除", OnClicked: func() {
				i := list.CurrentIndex()
				if i < 0 || i >= len(s.Recipients) {
					return
				}
				if walk.MsgBox(dlg, "公開鍵を削除", "選択した公開鍵を削除しますか？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
					return
				}
				candidate := config.Settings{Version: 1, Recipients: append([]config.Recipient(nil), s.Recipients...)}
				candidate.Recipients = append(candidate.Recipients[:i], candidate.Recipients[i+1:]...)
				if err := config.Save(path, candidate); err != nil {
					walk.MsgBox(dlg, "設定", "保存に失敗しました。", walk.MsgBoxIconError)
					return
				}
				s = candidate
				refresh()
				clear()
			}},
			PushButton{Text: "閉じる", OnClicked: func() { dlg.Accept() }},
		}},
	}}
	if err = dialog.Create(owner); err != nil {
		walk.MsgBox(owner, "公開鍵", "管理画面を開けません。", walk.MsgBoxIconError)
		return
	}
	refresh()
	dlg.Run()
}
