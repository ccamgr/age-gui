package job

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"age-gui/internal/archive"
)

// CleanupError identifies a temporary artifact that could not be removed.
// Its cause is retained for inspection but is never shown verbatim in the UI.
type CleanupError struct {
	Path string
	Err  error
}

func (e *CleanupError) Error() string { return "temporary output cleanup failed: " + e.Path }
func (e *CleanupError) Unwrap() error { return e.Err }

var (
	ErrSourceChanged      = errors.New("source changed after processing")
	ErrRecycleUnconfirmed = errors.New("recycling was not confirmed")
	ErrRecoveryLink       = errors.New("cannot create recovery link")
)

// Diagnostic returns a fixed message; it never reflects untrusted CLI output.
func Diagnostic(err error) string {
	if err == nil {
		return ""
	}
	var cleanup *CleanupError
	if errors.As(err, &cleanup) {
		return fmt.Sprintf("一時ファイルまたはフォルダを削除できませんでした。内容を確認して削除してください：%s", cleanup.Path)
	}
	var unsupported *archive.UnsupportedEntryError
	if errors.As(err, &unsupported) {
		return fmt.Sprintf("リンクまたは対応していないファイルが含まれています：%s", unsupported.Path)
	}
	switch {
	case errors.Is(err, ErrSourceChanged):
		return "処理後に元ファイルが変更されたため削除しませんでした。"
	case errors.Is(err, ErrRecycleUnconfirmed):
		return "ごみ箱への移動を確認できなかったため元ファイルを残しました。"
	case errors.Is(err, ErrRecoveryLink):
		return "ごみ箱への移動に必要なハードリンクを作成できません。ファイルシステムや権限を確認してください。"
	case errors.Is(err, os.ErrExist):
		return "出力先が既に存在します。"
	case errors.Is(err, os.ErrPermission):
		return "アクセスが拒否されました。権限やファイルの使用状況を確認してください。"
	case errors.Is(err, os.ErrNotExist):
		return "入力、出力先、identity または age が見つかりません。"
	case isNoSpace(err):
		return "出力先の空き容量が不足しています。"
	case isPathTooLong(err):
		return "ファイル名またはパスが長すぎます。短い場所や名前を使用してください。"
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "age が処理に失敗しました。鍵、入力ファイル、identity を確認してください。"
	}
	return "処理に失敗しました。入力、出力先、鍵、age の状態を確認してください。"
}
