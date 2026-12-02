package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"age-gui/internal/config"
	"age-gui/internal/job"
	"age-gui/internal/shellmenu"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

// Set by the verified distribution build.
var ageVersion = "開発版（未設定）"

// Walk's Synchronize schedules work asynchronously. Use this helper only
// from a worker goroutine when the following step depends on the UI result.
func runOnUIAndWait(window *walk.MainWindow, fn func()) {
	done := make(chan struct{})
	window.Synchronize(func() { defer close(done); fn() })
	<-done
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--register-menu" || os.Args[1] == "--unregister-menu") {
		var err error
		if os.Args[1] == "--register-menu" {
			var exe string
			exe, err = os.Executable()
			if err == nil {
				err = shellmenu.Register(exe)
			}
		} else {
			err = shellmenu.Unregister()
		}
		if err != nil {
			action := "登録"
			if os.Args[1] == "--unregister-menu" {
				action = "解除"
			}
			walk.MsgBox(nil, "右クリックメニュー", "右クリックメニューの"+action+"に失敗しました。アクセス権限と開発用証明書の信頼設定を確認し、README の手順を参照してください。", walk.MsgBoxIconError)
			os.Exit(1)
		}
		return
	}
	var window *walk.MainWindow
	var targets *walk.TextEdit
	var details *walk.TextEdit
	var archiveMode *walk.CheckBox
	var deleteAfterEncrypt, deleteAfterDecrypt, permanentDelete *walk.CheckBox
	var outputDir *walk.LineEdit
	var status *walk.Label
	var paths []string
	var cancel context.CancelFunc
	setPaths := func(p []string) {
		paths = append([]string(nil), p...)
		_ = targets.SetText(strings.Join(paths, "\r\n"))
	}
	start := func(operation job.Operation, explorer bool) {
		if cancel != nil {
			walk.MsgBox(window, "処理中", "処理の完了をお待ちください。", walk.MsgBoxIconInformation)
			return
		}
		if len(paths) == 0 {
			walk.MsgBox(window, "対象の選択", "ファイルを選択してください。", walk.MsgBoxIconInformation)
			return
		}
		for _, path := range paths {
			info, err := os.Stat(path)
			if err == nil && info.IsDir() {
				if walk.MsgBox(window, "フォルダの処理", "選択したフォルダ内のファイルを再帰的に処理します。続行しますか？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
					return
				}
				break
			}
		}
		var recipients []string
		if operation == job.Encrypt {
			settingsPath, err := config.Path()
			if err != nil {
				walk.MsgBox(window, "設定エラー", "設定を読み込めません。", walk.MsgBoxIconError)
				return
			}
			settings, err := config.Load(settingsPath)
			if err != nil {
				walk.MsgBox(window, "公開鍵", "公開鍵を読み込めません。", walk.MsgBoxIconWarning)
				return
			}
			if explorer {
				recipients = settings.Defaults()
				if len(recipients) == 0 {
					walk.MsgBox(window, "公開鍵", "有効な既定公開鍵を設定してください。", walk.MsgBoxIconWarning)
					return
				}
			} else {
				var accepted bool
				recipients, accepted = selectRecipients(window, settings)
				if !accepted {
					return
				}
			}
		}
		exe, err := os.Executable()
		if err != nil {
			walk.MsgBox(window, "エラー", "実行ファイルの場所を取得できません。", walk.MsgBoxIconError)
			return
		}
		ctx, stop := context.WithCancel(context.Background())
		selectedPaths := append([]string(nil), paths...)
		archiveSelected, destination := archiveMode.Checked(), outputDir.Text()
		deleteRequested := (operation == job.Encrypt && deleteAfterEncrypt.Checked()) || (operation == job.Decrypt && deleteAfterDecrypt.Checked())
		permanent := permanentDelete.Checked()
		deleteAfterEncrypt.SetChecked(false)
		deleteAfterDecrypt.SetChecked(false)
		permanentDelete.SetChecked(false)
		cancel = stop
		_ = status.SetText("対象を確認しています…")
		_ = details.SetText("")
		go func() {
			var items []job.Item
			var planErr error
			if operation == job.Encrypt && archiveSelected {
				items, planErr = job.PlanArchivesContext(ctx, selectedPaths)
			} else {
				items, planErr = job.PlanContext(ctx, selectedPaths, operation)
				if operation == job.Decrypt && archiveSelected {
					for i := range items {
						if strings.HasSuffix(strings.ToLower(items[i].Input), ".tar.age") {
							items[i].Archive = true
							items[i].Output = items[i].Input[:len(items[i].Input)-len(".tar.age")]
						}
					}
				}
			}
			var planningError string
			if planErr != nil && ctx.Err() == nil {
				planningError = planErr.Error()
			}
			if ctx.Err() == nil && destination != "" {
				planErr = job.RemapOutputs(items, selectedPaths, destination)
			} else {
				planErr = nil
			}
			var identity []byte
			var identityFile string
			ready := false
			runOnUIAndWait(window, func() {
				if ctx.Err() != nil {
					return
				}
				if planErr != nil {
					walk.MsgBox(window, "出力先", "出力先を確認してください。", walk.MsgBoxIconError)
					return
				}
				if len(items) == 0 {
					walk.MsgBox(window, "対象エラー", "処理できるファイルがありません。\n"+planningError, walk.MsgBoxIconError)
					return
				}
				if planningError != "" && walk.MsgBox(window, "一部の対象を処理できません", "次の対象は処理できません。残りの対象を処理しますか？\n\n"+planningError, walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
					return
				}
				if !resolveConflicts(window, items) {
					return
				}
				if operation == job.Decrypt {
					var accepted bool
					identity, identityFile, accepted = promptIdentity(window)
					if !accepted {
						return
					}
				}
				ready = true
				_ = status.SetText("処理しています…")
			})
			if !ready {
				clear(identity)
				window.Synchronize(func() { stop(); cancel = nil; _ = status.SetText("処理を開始しませんでした。") })
				return
			}
			defer clear(identity)
			var progress progressCounts
			results := job.RunBatch(ctx, job.Request{Executable: filepath.Join(filepath.Dir(exe), "age.exe"), Operation: operation, Recipients: recipients, Identity: identity, IdentityFile: identityFile}, items, func(r job.Result) {
				progress.record(r.Status)
				message := progress.text(len(items), r.Item.Input)
				window.Synchronize(func() { _ = status.SetText(message) })
			})
			clear(identity)
			var deletionMessages []string
			if deleteRequested {
				var candidates []job.Result
				for _, r := range results {
					if r.Status == job.Succeeded && r.SourceInfo != nil {
						candidates = append(candidates, r)
					} else if r.Status == job.Succeeded && r.Item.Archive && operation == job.Encrypt {
						for _, source := range r.ArchiveSources {
							candidates = append(candidates, job.Result{Item: job.Item{Input: source.Path}, Status: job.Succeeded, SourceInfo: source.Info})
						}
						if len(r.ArchiveSources) == 0 {
							deletionMessages = append(deletionMessages, "削除するファイルはありません："+r.Item.Input)
						}
					} else if r.Status == job.Succeeded {
						deletionMessages = append(deletionMessages, "削除対象外（通常ファイルとして確認できません）："+r.Item.Input)
					}
				}
				confirmed := false
				if len(candidates) > 0 && ctx.Err() == nil {
					runOnUIAndWait(window, func() { confirmed = confirmDeletion(window, candidates, permanent) })
				}
				if confirmed {
					for _, r := range candidates {
						if ctx.Err() != nil {
							deletionMessages = append(deletionMessages, "削除を中止："+r.Item.Input)
							continue
						}
						var removeErr error
						if permanent {
							removeErr = job.DeletePermanent(r)
						} else {
							removeErr = job.MoveToRecycle(r)
						}
						if removeErr != nil {
							deletionMessages = append(deletionMessages, "削除失敗（"+job.Diagnostic(removeErr)+"）："+r.Item.Input)
						} else if permanent {
							deletionMessages = append(deletionMessages, "完全削除："+r.Item.Input)
						} else {
							deletionMessages = append(deletionMessages, "ごみ箱へ移動："+r.Item.Input)
						}
					}
				}
			}
			var ok, failed, skipped, cancelled, pending int
			var lines []string
			if planningError != "" {
				lines = append(lines, "対象の列挙エラー："+planningError)
			}
			for _, r := range results {
				label := ""
				switch r.Status {
				case job.Succeeded:
					ok++
					label = "成功"
				case job.Skipped:
					skipped++
					label = "スキップ（出力先が存在）"
				case job.Cancelled:
					cancelled++
					label = "キャンセル"
				case job.Pending:
					pending++
					label = "未処理"
				default:
					failed++
					label = "失敗（" + job.Diagnostic(r.Err) + "）"
				}
				lines = append(lines, label+"："+r.Item.Input)
			}
			lines = append(lines, deletionMessages...)
			window.Synchronize(func() {
				stop()
				cancel = nil
				_ = status.SetText(fmt.Sprintf("成功 %d、失敗 %d、スキップ %d、中止 %d、未処理 %d", ok, failed, skipped, cancelled, pending))
				_ = details.SetText(strings.Join(lines, "\r\n"))
			})
		}()
	}
	mainWindow := MainWindow{
		AssignTo: &window, Title: "age GUI", MinSize: Size{Width: 600, Height: 400}, Layout: VBox{},
		OnDropFiles: func(files []string) { setPaths(files) },
		Children: []Widget{
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				PushButton{Text: "アプリについて", OnClicked: func() {
					walk.MsgBox(window, "age GUI", "同梱 age："+ageVersion+"\nライセンスはインストール先の licenses フォルダにあります。", walk.MsgBoxIconInformation)
				}},
				PushButton{Text: "公開鍵の管理", OnClicked: func() { manageRecipients(window) }},
				PushButton{Text: "右クリックメニューを登録", OnClicked: func() {
					exe, err := os.Executable()
					if err == nil {
						err = shellmenu.Register(exe)
					}
					if err != nil {
						walk.MsgBox(window, "登録", "右クリックメニューを登録できません。従来メニューの登録は完了している場合があります。開発用証明書の信頼設定とアクセス権限を確認し、README を参照してください。", walk.MsgBoxIconError)
					} else {
						walk.MsgBox(window, "登録", "現在のユーザーに登録しました。", walk.MsgBoxIconInformation)
					}
				}},
				PushButton{Text: "右クリックメニューを解除", OnClicked: func() {
					if err := shellmenu.Unregister(); err != nil {
						walk.MsgBox(window, "解除", "右クリックメニューを解除できません。現在のユーザーのレジストリへのアクセス権限を確認し、README の「右クリックメニューの解除」を参照してください。", walk.MsgBoxIconError)
					} else {
						walk.MsgBox(window, "解除", "現在のユーザーの登録を解除しました。", walk.MsgBoxIconInformation)
					}
				}},
			}},
			Label{Text: "ファイルまたはフォルダを選択、またはここにドロップしてください。"},
			TextEdit{AssignTo: &targets, ReadOnly: true},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &archiveMode, Text: "フォルダを単一の tar.age にする／復号時に tar.age を展開する"}, HSpacer{}}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &deleteAfterEncrypt, Text: "暗号化成功後に元ファイルを削除する（既定：ごみ箱）"}, HSpacer{}}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &deleteAfterDecrypt, Text: "復号成功後に暗号化済みファイルを削除する（既定：ごみ箱）"}, HSpacer{}}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &permanentDelete, Text: "ごみ箱を使わず完全削除する"}, HSpacer{}}},
			Label{Text: "出力先（空欄の場合は元と同じ場所）"},
			Composite{Layout: HBox{}, Children: []Widget{
				LineEdit{AssignTo: &outputDir, ReadOnly: true},
				PushButton{Text: "出力先を選択", OnClicked: func() {
					dlg := new(walk.FileDialog)
					dlg.Title = "出力先フォルダ"
					if ok, err := dlg.ShowBrowseFolder(window); err == nil && ok {
						_ = outputDir.SetText(dlg.FilePath)
					}
				}},
				PushButton{Text: "元の場所", OnClicked: func() { _ = outputDir.SetText("") }},
			}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				PushButton{Text: "ファイルを選択", OnClicked: func() {
					dlg := new(walk.FileDialog)
					dlg.Title = "暗号化するファイル"
					if ok, err := dlg.ShowOpenMultiple(window); err == nil && ok {
						setPaths(dlg.FilePaths)
					}
				}},
				PushButton{Text: "フォルダを選択", OnClicked: func() {
					dlg := new(walk.FileDialog)
					dlg.Title = "処理するフォルダ"
					if ok, err := dlg.ShowBrowseFolder(window); err == nil && ok {
						setPaths([]string{dlg.FilePath})
					}
				}},
				PushButton{Text: "暗号化", OnClicked: func() { start(job.Encrypt, false) }},
				PushButton{Text: "復号", OnClicked: func() { start(job.Decrypt, false) }},
				PushButton{Text: "キャンセル", OnClicked: func() {
					if cancel != nil {
						cancel()
					}
				}},
			}},
			Label{AssignTo: &status, Text: "準備完了"},
			TextEdit{AssignTo: &details, ReadOnly: true},
		},
	}
	if err := mainWindow.Create(); err != nil {
		walk.MsgBox(nil, "age GUI 起動エラー", "画面を作成できませんでした。\n\n"+err.Error(), walk.MsgBoxIconError)
		return
	}
	window.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if cancel != nil {
			*canceled = true
			walk.MsgBox(window, "処理中", "キャンセルして処理の終了を待ってください。", walk.MsgBoxIconInformation)
		}
	})
	window.Show()
	if len(os.Args) >= 3 && (os.Args[1] == "--encrypt" || os.Args[1] == "--decrypt") {
		setPaths(os.Args[2:])
		if os.Args[1] == "--encrypt" {
			start(job.Encrypt, true)
		} else {
			start(job.Decrypt, true)
		}
	}
	window.Run()
}
