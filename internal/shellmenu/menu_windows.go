// Package shellmenu registers Explorer commands for the current user.
package shellmenu

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

type entry struct{ path, label, operation string }

var entries = []entry{
	{`Software\Classes\*\shell\AgeGuiEncrypt`, "age で暗号化", "encrypt"},
	{`Software\Classes\Directory\shell\AgeGuiEncrypt`, "age で暗号化", "encrypt"},
	{`Software\Classes\SystemFileAssociations\.age\shell\AgeGuiDecrypt`, "age で復号", "decrypt"},
}

const classID = `{D763090D-1679-48E0-ABF7-8762E48EC83D}`

var extensionPaths = []string{
	`Software\Classes\*\shellex\ContextMenuHandlers\AgeGui`,
	`Software\Classes\Directory\shellex\ContextMenuHandlers\AgeGui`,
}

const classPath = `Software\Classes\CLSID\` + classID

// Set by distribution builds to a versioned filename, so upgrades never
// overwrite a DLL currently loaded by Explorer.
var ShellDLLName = "age-shell.dll"

// Register writes only under HKCU. Paths with quotes cannot be represented
// safely in this shell command template and are rejected.
func Register(executable string) error {
	if !filepath.IsAbs(executable) || strings.ContainsAny(executable, "\"\x00%") {
		return errors.New("invalid executable path")
	}
	dll := filepath.Join(filepath.Dir(executable), ShellDLLName)
	info, err := os.Stat(dll)
	if err != nil {
		return fmt.Errorf("Explorer extension not found: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("Explorer extension is not a file")
	}
	if err := registerExtension(registry.CURRENT_USER, classPath, extensionPaths, dll); err != nil {
		return err
	}
	if err := unregister(registry.CURRENT_USER, entries); err != nil {
		return err
	}
	return modernMenu(executable, "register")
}

func registerExtension(root registry.Key, clsidPath string, handlers []string, dll string) error {
	if !filepath.IsAbs(dll) || strings.ContainsAny(dll, "\"\x00%") {
		return errors.New("invalid extension path")
	}
	server, _, err := registry.CreateKey(root, clsidPath+`\InprocServer32`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	err = server.SetStringValue("", dll)
	if err == nil {
		err = server.SetStringValue("ThreadingModel", "Apartment")
	}
	server.Close()
	if err != nil {
		return err
	}
	for _, path := range handlers {
		key, _, err := registry.CreateKey(root, path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = key.SetStringValue("", classID)
		key.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func unregisterExtension(root registry.Key, clsidPath string, handlers []string) error {
	var errs []error
	paths := append([]string(nil), handlers...)
	paths = append(paths, clsidPath+`\InprocServer32`, clsidPath)
	for _, path := range paths {
		if err := registry.DeleteKey(root, path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func register(root registry.Key, registrations []entry, executable string) error {
	if !filepath.IsAbs(executable) || strings.ContainsAny(executable, "\"\x00%") {
		return errors.New("invalid executable path")
	}
	for _, e := range registrations {
		key, _, err := registry.CreateKey(root, e.path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = key.SetStringValue("", e.label)
		key.Close()
		if err != nil {
			return err
		}
		command, _, err := registry.CreateKey(root, e.path+`\command`, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = command.SetStringValue("", fmt.Sprintf(`"%s" --%s "%%1"`, executable, e.operation))
		command.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func Unregister() error {
	executable, err := os.Executable()
	if err == nil {
		err = modernMenu(executable, "unregister")
	}
	return errors.Join(err, unregisterExtension(registry.CURRENT_USER, classPath, extensionPaths), unregister(registry.CURRENT_USER, entries))
}

func modernMenu(executable, operation string) error {
	dir := filepath.Dir(executable)
	return modernMenuAt(filepath.Join(dir, "age-modern-menu.ps1"), dir, operation)
}

// PrepareUpgrade removes this user's registrations using the new installer’s
// script, before any files in the existing installation are replaced.
func PrepareUpgrade(script, dir string) (bool, error) {
	registered := false
	paths := append(append([]string(nil), extensionPaths...), entries[0].path, entries[1].path, entries[2].path)
	for _, path := range paths {
		key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		key.Close()
		registered = true
	}
	if err := modernMenuAt(script, dir, "unregister"); err != nil {
		return registered, fmt.Errorf("Windows 11 メニューの登録解除: %w", err)
	}
	if err := errors.Join(unregisterExtension(registry.CURRENT_USER, classPath, extensionPaths), unregister(registry.CURRENT_USER, entries)); err != nil {
		return registered, fmt.Errorf("従来のメニューの登録解除: %w", err)
	}
	return registered, nil
}

func modernMenuAt(script, dir, operation string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-Operation", operation, "-InstallDirectory", dir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("modern menu operation timed out: %w", ctx.Err())
		}
		detail := strings.TrimSpace(strings.ToValidUTF8(string(output), "�"))
		detail = strings.ReplaceAll(detail, "\x00", "")
		if len(detail) > 4096 {
			detail = detail[:4096]
		}
		if detail != "" {
			return fmt.Errorf("modern menu operation failed: %w\n%s", err, detail)
		}
		return fmt.Errorf("modern menu registration failed: %w", err)
	}
	return nil
}

func unregister(root registry.Key, registrations []entry) error {
	var errs []error
	for _, e := range registrations {
		for _, path := range []string{e.path + `\command`, e.path} {
			if err := registry.DeleteKey(root, path); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}
