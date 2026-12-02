package shellmenu

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestRegisterAndUnregisterOnlySelectedKeys(t *testing.T) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	path := `Software\age-gui-test-` + hex.EncodeToString(id[:])
	root, existed, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	if existed {
		root.Close()
		t.Fatal("unexpected existing test key")
	}
	t.Cleanup(func() {
		_ = unregister(root, []entry{{path: "verb"}})
		root.Close()
		_ = registry.DeleteKey(registry.CURRENT_USER, path)
	})
	if err := root.SetStringValue("untouched", "value"); err != nil {
		t.Fatal(err)
	}
	registrations := []entry{{path: "verb", label: "age で暗号化", operation: "encrypt"}}
	exe := filepath.Join(t.TempDir(), "age-gui.exe")
	if err := register(root, registrations, exe); err != nil {
		t.Fatal(err)
	}
	command, err := registry.OpenKey(root, `verb\command`, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	value, _, err := command.GetStringValue("")
	command.Close()
	if err != nil || value != `"`+exe+`" --encrypt "%1"` {
		t.Fatalf("unexpected command: %q %v", value, err)
	}
	if err := unregister(root, registrations); err != nil {
		t.Fatal(err)
	}
	if key, err := registry.OpenKey(root, "verb", registry.QUERY_VALUE); !os.IsNotExist(err) {
		if err == nil {
			key.Close()
		}
		t.Fatalf("verb remains: %v", err)
	}
	value, _, err = root.GetStringValue("untouched")
	if err != nil || value != "value" {
		t.Fatalf("unrelated setting changed: %q %v", value, err)
	}
}

func TestRejectUnsafeExecutablePath(t *testing.T) {
	if err := register(registry.CURRENT_USER, nil, `C:\bad%PATH%\app.exe`); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("unsafe path accepted: %v", err)
	}
}

func TestExtensionRegistration(t *testing.T) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	path := `Software\age-gui-test-` + hex.EncodeToString(id[:])
	root, existed, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	if existed {
		root.Close()
		t.Fatal("unexpected existing test key")
	}
	handlers := []string{"file", "directory"}
	t.Cleanup(func() {
		_ = unregisterExtension(root, "class", handlers)
		root.Close()
		_ = registry.DeleteKey(registry.CURRENT_USER, path)
	})
	dll := filepath.Join(t.TempDir(), "age-shell.dll")
	if err := registerExtension(root, "class", handlers, dll); err != nil {
		t.Fatal(err)
	}
	server, err := registry.OpenKey(root, `class\InprocServer32`, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	value, _, err := server.GetStringValue("")
	model, _, modelErr := server.GetStringValue("ThreadingModel")
	server.Close()
	if err != nil || value != dll || modelErr != nil || model != "Apartment" {
		t.Fatalf("unexpected server: %q %q %v %v", value, model, err, modelErr)
	}
	for _, handler := range handlers {
		key, err := registry.OpenKey(root, handler, registry.QUERY_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		value, _, err := key.GetStringValue("")
		key.Close()
		if err != nil || value != classID {
			t.Fatalf("unexpected handler %s: %q %v", handler, value, err)
		}
	}
	if err := unregisterExtension(root, "class", handlers); err != nil {
		t.Fatal(err)
	}
	if key, err := registry.OpenKey(root, "class", registry.QUERY_VALUE); !os.IsNotExist(err) {
		if err == nil {
			key.Close()
		}
		t.Fatalf("class remains: %v", err)
	}
}

func TestModernMenuReportsPowerShellError(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "failure.ps1")
	if err := os.WriteFile(script, []byte("[Console]::Error.WriteLine('diagnostic-marker'); exit 7\n"), 0600); err != nil {
		t.Fatal(err)
	}
	err := modernMenuAt(script, dir, "unregister")
	if err == nil || !strings.Contains(err.Error(), "diagnostic-marker") {
		t.Fatalf("missing PowerShell error detail: %v", err)
	}
}
