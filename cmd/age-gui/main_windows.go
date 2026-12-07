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
	"errors"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows"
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
	explorerLaunch := len(os.Args) >= 3 && (os.Args[1] == "--encrypt" || os.Args[1] == "--decrypt")
	pipeName, security, err := instanceAddress()
	if err != nil {
		walk.MsgBox(nil, "age GUI", "起動状態を確認できません。", walk.MsgBoxIconError)
		return
	}
	name, _ := windows.UTF16PtrFromString(`Local\` + strings.TrimPrefix(pipeName, `\\.\pipe\`))
	mutex, err := windows.CreateMutex(nil, false, name)
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if err := forwardLaunch(pipeName, os.Args[1:]); err != nil {
			walk.MsgBox(nil, "age GUI", "起動中のアプリに接続できません。", walk.MsgBoxIconError)
		}
		return
	}
	if err != nil {
		walk.MsgBox(nil, "age GUI", "起動状態を確認できません。", walk.MsgBoxIconError)
		return
	}

	var window *walk.MainWindow
	var targets *walk.ListBox
	var details *walk.TextEdit
	var archiveMode *walk.CheckBox
	var deleteAfterEncrypt, deleteAfterDecrypt, permanentDelete *walk.CheckBox
	var outputDir *walk.LineEdit
	var status *walk.Label
	var deleteModeHint *walk.Label
	var paths []string
	interactive := !explorerLaunch
	settingsPath, settingsErr := config.Path()
	settings := config.Settings{Version: 1}
	if settingsErr == nil {
		settings, settingsErr = config.Load(settingsPath)
	}
	if settingsErr != nil {
		walk.MsgBox(nil, "設定エラー", "設定を読み込めません。", walk.MsgBoxIconError)
		return
	}
	var cancel context.CancelFunc
	var preparing bool
	setPaths := func(p []string) {
		paths = append([]string(nil), p...)
		_ = targets.SetModel(paths)
	}
	addPaths := func(p []string) {
		combined := append([]string(nil), paths...)
		seen := make(map[string]bool, len(combined))
		for _, path := range combined {
			if absolute, err := filepath.Abs(path); err == nil {
				seen[strings.ToLower(filepath.Clean(absolute))] = true
			}
		}
		for _, path := range p {
			absolute, err := filepath.Abs(path)
			if err != nil {
				continue
			}
			key := strings.ToLower(filepath.Clean(absolute))
			if !seen[key] {
				seen[key] = true
				combined = append(combined, absolute)
			}
		}
		setPaths(combined)
	}
	start := func(operation job.Operation, explorer bool) {
		if cancel != nil || preparing {
			walk.MsgBox(window, "処理中", "処理の完了をお待ちください。", walk.MsgBoxIconInformation)
			return
		}
		if len(paths) == 0 {
			walk.MsgBox(window, "対象の選択", "ファイルを選択してください。", walk.MsgBoxIconInformation)
			return
		}
		// Freeze the whole request before any modal dialog can process another launch.
		preparing = true
		defer func() { preparing = false }()
		selectedPaths := append([]string(nil), paths...)
		archiveSelected, destination := archiveMode.Checked(), outputDir.Text()
		if explorer {
			destination = ""
		}
		deleteRequested := (operation == job.Encrypt && deleteAfterEncrypt.Checked()) || (operation == job.Decrypt && deleteAfterDecrypt.Checked())
		permanent := permanentDelete.Checked()
		for _, path := range selectedPaths {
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
				window.Synchronize(func() {
					stop()
					cancel = nil
					_ = status.SetText("処理を開始しませんでした。")
					if explorer && !interactive {
						window.Close()
					}
				})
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
			deletionMessages, deletionSucceeded, deletionFailed := deleteSuccessful(ctx, results, operation, deleteRequested, permanent)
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
				summary := fmt.Sprintf("処理：成功 %d、失敗 %d、スキップ %d、中止 %d、未処理 %d", ok, failed, skipped, cancelled, pending)
				if deleteRequested {
					summary += fmt.Sprintf(" / 元ファイルの削除：成功 %d、失敗・中止 %d", deletionSucceeded, deletionFailed)
				}
				_ = status.SetText(summary)
				_ = details.SetText(strings.Join(lines, "\r\n"))
				if explorer {
					icon := walk.MsgBoxIconInformation
					if failed > 0 || skipped > 0 || cancelled > 0 || pending > 0 || planningError != "" || deletionFailed > 0 {
						icon = walk.MsgBoxIconWarning
					}
					walk.MsgBox(nil, "処理結果", status.Text()+"\n\n"+strings.Join(lines, "\n"), icon)
					if !interactive {
						window.Close()
					}
				}
			})
		}()
	}
	var menuBusy bool
	menuOperation := func(register bool) {
		if menuBusy || cancel != nil {
			return
		}
		menuBusy = true
		_ = status.SetText("右クリックメニューを更新しています…")
		window.SetEnabled(false)
		go func() {
			var err error
			if register {
				var exe string
				exe, err = os.Executable()
				if err == nil {
					err = shellmenu.Register(exe)
				}
			} else {
				err = shellmenu.Unregister()
			}
			window.Synchronize(func() {
				menuBusy = false
				window.SetEnabled(true)
				_ = status.SetText("準備完了")
				if err != nil {
					walk.MsgBox(window, "右クリックメニュー", "メニューを更新できません。証明書とアクセス権限を確認してください。", walk.MsgBoxIconError)
				} else {
					walk.MsgBox(window, "右クリックメニュー", "メニューを更新しました。", walk.MsgBoxIconInformation)
				}
			})
		}()
	}
	mainWindow := MainWindow{
		AssignTo: &window, Title: "age GUI", Visible: false, MinSize: Size{Width: 450, Height: 300}, Size: Size{Width: 550, Height: 580}, Layout: VBox{},
		OnDropFiles: func(files []string) { addPaths(files) },
		Children: []Widget{
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				PushButton{Text: "アプリについて", OnClicked: func() {
					walk.MsgBox(window, "age GUI", "同梱 age："+ageVersion+"\nライセンスはインストール先の licenses フォルダにあります。", walk.MsgBoxIconInformation)
				}},
				PushButton{Text: "公開鍵の管理", OnClicked: func() { manageRecipients(window) }},
				PushButton{Text: "メニューを登録", OnClicked: func() { menuOperation(true) }},
				PushButton{Text: "メニューを解除", OnClicked: func() { menuOperation(false) }},
			}},
			Label{Text: "ファイルまたはフォルダを選択、またはここにドロップしてください。"},
			ListBox{AssignTo: &targets},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				PushButton{Text: "選択した対象を削除", OnClicked: func() {
					i := targets.CurrentIndex()
					if i >= 0 && i < len(paths) {
						setPaths(append(append([]string(nil), paths[:i]...), paths[i+1:]...))
					}
				}},
				PushButton{Text: "すべてクリア", OnClicked: func() { setPaths(nil) }},
			}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &archiveMode, Text: "フォルダを tar.age にする／tar.age を展開"}, HSpacer{}}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &deleteAfterEncrypt, Text: "暗号化後に元ファイルを削除"}, HSpacer{}}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &deleteAfterDecrypt, Text: "復号後に元ファイルを削除"}, HSpacer{}}},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{CheckBox{AssignTo: &permanentDelete, Text: "ごみ箱を使わず完全削除する"}, HSpacer{}}},
			Label{AssignTo: &deleteModeHint, Text: "削除設定は保存され、右クリックにも適用されます。"},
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
					dlg.Title = "処理するファイル"
					if ok, err := dlg.ShowOpenMultiple(window); err == nil && ok {
						addPaths(dlg.FilePaths)
					}
				}},
				PushButton{Text: "フォルダを選択", OnClicked: func() {
					dlg := new(walk.FileDialog)
					dlg.Title = "処理するフォルダ"
					if ok, err := dlg.ShowBrowseFolder(window); err == nil && ok {
						addPaths([]string{dlg.FilePath})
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
		if cancel != nil || menuBusy || preparing {
			*canceled = true
			walk.MsgBox(window, "処理中", "キャンセルして処理の終了を待ってください。", walk.MsgBoxIconInformation)
		}
	})
	archiveMode.SetChecked(settings.Options.Archive)
	deleteAfterEncrypt.SetChecked(settings.Options.DeleteAfterEncrypt)
	deleteAfterDecrypt.SetChecked(settings.Options.DeleteAfterDecrypt)
	permanentDelete.SetChecked(settings.Options.PermanentDelete)
	saveOptions := func() {
		s, err := config.Load(settingsPath)
		if err == nil {
			s.Options = config.Options{Archive: archiveMode.Checked(), DeleteAfterEncrypt: deleteAfterEncrypt.Checked(), DeleteAfterDecrypt: deleteAfterDecrypt.Checked(), PermanentDelete: permanentDelete.Checked()}
			err = config.Save(settingsPath, s)
		}
		if err != nil {
			walk.MsgBox(window, "設定", "オプションを保存できません。", walk.MsgBoxIconError)
		}
	}
	updateDeleteHint := func() {
		message := "削除設定は保存され、右クリックにも適用されます。"
		if permanentDelete.Checked() && (deleteAfterEncrypt.Checked() || deleteAfterDecrypt.Checked()) {
			message = "完全削除が有効です。この設定は右クリックにも適用されます。"
		}
		_ = deleteModeHint.SetText(message)
	}
	updateDeleteHint()
	for _, box := range []*walk.CheckBox{deleteAfterEncrypt, deleteAfterDecrypt, permanentDelete} {
		box.CheckedChanged().Attach(updateDeleteHint)
	}
	for _, box := range []*walk.CheckBox{archiveMode, deleteAfterEncrypt, deleteAfterDecrypt, permanentDelete} {
		box.CheckedChanged().Attach(saveOptions)
	}
	handleLaunch := func(args []string) {
		window.Synchronize(func() {
			if len(args) == 0 {
				interactive = true
				window.Show()
				window.SetFocus()
				return
			}
			if cancel != nil || menuBusy || preparing {
				walk.MsgBox(nil, "処理中", "処理の完了後にもう一度実行してください。", walk.MsgBoxIconWarning)
				return
			}
			setPaths(args[1:])
			if args[0] == "--encrypt" {
				start(job.Encrypt, true)
			} else {
				start(job.Decrypt, true)
			}
			if cancel == nil && !interactive {
				window.Close()
			}
		})
	}
	listener, err := listenLaunches(pipeName, security, handleLaunch)
	if err != nil {
		walk.MsgBox(nil, "age GUI", "起動の準備に失敗しました。", walk.MsgBoxIconError)
		return
	}
	defer listener.Close()
	if interactive {
		window.Show()
	}
	if explorerLaunch {
		handleLaunch(os.Args[1:])
	}

	window.Run()
}
