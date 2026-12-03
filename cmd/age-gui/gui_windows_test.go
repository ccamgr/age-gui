package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"age-gui/internal/config"
	"age-gui/internal/job"
	"golang.org/x/sys/windows"
)

// The fixture is public and only used in disposable test data.
const guiTestRecipient = "age1xmwwc06ly3ee5rytxm9mflaz2u56jjj36s0mypdrwsvlul66mv4q47ryef"
const guiTestIdentity = "AGE-SECRET-KEY-1EGTZVFFV20835NWYV6270LXYVK2VKNX2MMDKWYKLMGR48UAWX40Q2P2LM0\n"

// Wait for the application's completion dialog, not merely for the output
// name, which becomes visible while a file is still being copied.
func waitForResultDialog(t *testing.T, pid int) {
	t.Helper()
	user32 := windows.NewLazySystemDLL("user32.dll")
	findWindow := user32.NewProc("FindWindowW")
	getPID := user32.NewProc("GetWindowThreadProcessId")
	title, _ := windows.UTF16PtrFromString("処理結果")
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		h, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(title)))
		var actual uint32
		if h != 0 {
			getPID.Call(h, uintptr(unsafe.Pointer(&actual)))
		}
		if actual == uint32(pid) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("result dialog did not appear")
}

func TestExplorerOneClickEncryption(t *testing.T) {
	app := os.Getenv("AGE_GUI_TEST_GUI")
	age := os.Getenv("AGE_GUI_TEST_AGE")
	if app == "" || age == "" {
		t.Skip("set AGE_GUI_TEST_GUI and AGE_GUI_TEST_AGE for the GUI integration test")
	}
	dir := t.TempDir()
	appData := filepath.Join(dir, "profile")
	settings := config.Settings{Version: 1, Recipients: []config.Recipient{{Name: "test", Key: guiTestRecipient, Enabled: true, Default: true}}}
	if err := config.Save(filepath.Join(appData, "age-gui", "settings.json"), settings); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "input with spaces.txt")
	contents := []byte("GUI integration test")
	if err := os.WriteFile(input, contents, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(app, "--encrypt", input)
	cmd.Env = append(os.Environ(), "APPDATA="+appData)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	output := input + ".age"
	waitForResultDialog(t, cmd.Process.Pid)
	if _, err := os.Stat(input); err != nil {
		t.Fatalf("default action removed the source: %v", err)
	}
	restored := filepath.Join(dir, "restored.txt")
	if err := job.Execute(context.Background(), job.Request{Executable: age, Operation: job.Decrypt, Item: job.Item{Input: output, Output: restored}, Identity: []byte(guiTestIdentity)}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(restored)
	if err != nil || string(got) != string(contents) {
		t.Fatalf("restored content %q: %v", got, err)
	}
}

func TestExplorerMultipleFiles(t *testing.T) {
	app, age := os.Getenv("AGE_GUI_TEST_GUI"), os.Getenv("AGE_GUI_TEST_AGE")
	if app == "" || age == "" {
		t.Skip("set AGE_GUI_TEST_GUI and AGE_GUI_TEST_AGE for the GUI integration test")
	}
	dir := t.TempDir()
	appData := filepath.Join(dir, "profile")
	settings := config.Settings{Version: 1, Recipients: []config.Recipient{{Name: "test", Key: guiTestRecipient, Enabled: true, Default: true}}}
	if err := config.Save(filepath.Join(appData, "age-gui", "settings.json"), settings); err != nil {
		t.Fatal(err)
	}
	inputs := []string{filepath.Join(dir, "first file.txt"), filepath.Join(dir, "second file.txt")}
	for _, path := range inputs {
		if err := os.WriteFile(path, []byte(filepath.Base(path)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(app, append([]string{"--encrypt"}, inputs...)...)
	cmd.Env = append(os.Environ(), "APPDATA="+appData)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	waitForResultDialog(t, cmd.Process.Pid)
	for _, input := range inputs {
		if _, err := os.Stat(input); err != nil {
			t.Fatalf("source was removed: %v", err)
		}
		restored := input + ".restored"
		if err := job.Execute(context.Background(), job.Request{Executable: age, Operation: job.Decrypt, Item: job.Item{Input: input + ".age", Output: restored}, Identity: []byte(guiTestIdentity)}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(restored)
		if err != nil || string(data) != filepath.Base(input) {
			t.Fatalf("wrong output: %q %v", data, err)
		}
	}
}

func TestExplorerDecryptionWithDirectIdentity(t *testing.T) {
	runExplorerDecryption(t, true)
}

func TestExplorerDecryptionWithIdentityFile(t *testing.T) {
	runExplorerDecryption(t, false)
}

func runExplorerDecryption(t *testing.T, direct bool) {
	t.Helper()
	app, age := os.Getenv("AGE_GUI_TEST_GUI"), os.Getenv("AGE_GUI_TEST_AGE")
	if app == "" || age == "" {
		t.Skip("set AGE_GUI_TEST_GUI and AGE_GUI_TEST_AGE for the GUI integration test")
	}
	dir := t.TempDir()
	input, encrypted, restored := filepath.Join(dir, "source.txt"), filepath.Join(dir, "restored.txt.age"), filepath.Join(dir, "restored.txt")
	contents := []byte("GUI decryption integration")
	if err := os.WriteFile(input, contents, 0600); err != nil {
		t.Fatal(err)
	}
	if err := job.Execute(context.Background(), job.Request{Executable: age, Operation: job.Encrypt, Item: job.Item{Input: input, Output: encrypted}, Recipients: []string{guiTestRecipient}}); err != nil {
		t.Fatal(err)
	}
	identityPath := filepath.Join(dir, "identity.txt")
	if !direct {
		if err := os.WriteFile(identityPath, []byte(guiTestIdentity), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(app, "--decrypt", encrypted)
	cmd.Env = append(os.Environ(), "APPDATA="+filepath.Join(dir, "profile"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	user32 := windows.NewLazySystemDLL("user32.dll")
	findWindow := user32.NewProc("FindWindowW")
	getPID := user32.NewProc("GetWindowThreadProcessId")
	title, _ := windows.UTF16PtrFromString("復号鍵")
	var dialog uintptr
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		h, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(title)))
		var pid uint32
		if h != 0 {
			getPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		}
		if pid == uint32(cmd.Process.Pid) {
			dialog = h
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if dialog == 0 {
		t.Fatal("identity dialog did not appear")
	}
	mainTitle, _ := windows.UTF16PtrFromString("age GUI")
	mainWindow, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(mainTitle)))
	if mainWindow != 0 {
		var pid uint32
		getPID.Call(mainWindow, uintptr(unsafe.Pointer(&pid)))
		visible, _, _ := user32.NewProc("IsWindowVisible").Call(mainWindow)
		if pid == uint32(cmd.Process.Pid) && visible != 0 {
			t.Fatal("main window is visible during Explorer decryption")
		}
	}
	var identityEdit, submit uintptr
	getClass := user32.NewProc("GetClassNameW")
	getText := user32.NewProc("GetWindowTextW")
	getStyle := user32.NewProc("GetWindowLongW")
	callback := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var class, text [256]uint16
		getClass.Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		getText.Call(hwnd, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
		style, _, _ := getStyle.Call(hwnd, ^uintptr(15)) // GWL_STYLE = -16
		if strings.EqualFold(windows.UTF16ToString(class[:]), "Edit") && ((style&0x20 != 0) == direct) {
			identityEdit = hwnd
		}
		if strings.EqualFold(windows.UTF16ToString(class[:]), "Button") && windows.UTF16ToString(text[:]) == "復号" {
			submit = hwnd
		}
		return 1
	})
	user32.NewProc("EnumChildWindows").Call(dialog, callback, 0)
	if identityEdit == 0 || submit == 0 {
		t.Fatalf("identity controls not found: edit=%x submit=%x", identityEdit, submit)
	}
	value := identityPath
	if direct {
		value = strings.TrimSpace(guiTestIdentity)
	}
	secret, _ := windows.UTF16PtrFromString(value)
	var result uintptr
	ok, _, _ := user32.NewProc("SendMessageTimeoutW").Call(identityEdit, 0x000c, 0, uintptr(unsafe.Pointer(secret)), 2, 5000, uintptr(unsafe.Pointer(&result))) // WM_SETTEXT
	if ok == 0 || result == 0 {
		t.Fatal("could not populate identity input")
	}
	user32.NewProc("PostMessageW").Call(submit, 0x00f5, 0, 0) // BM_CLICK
	waitForResultDialog(t, cmd.Process.Pid)
	got, err := os.ReadFile(restored)
	if err != nil || string(got) != string(contents) {
		t.Fatalf("restored content %q: %v", got, err)
	}
	if _, err := os.Stat(encrypted); err != nil {
		t.Fatalf("default action removed the encrypted source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "profile", "age-gui", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("decryption persisted settings: %v", err)
	}
}
