package main

import (
	"bytes"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// Check the executable that will actually be packaged, not the test binary.
func TestExecutableManifest(t *testing.T) {
	path := os.Getenv("AGE_GUI_TEST_GUI")
	if path == "" {
		t.Skip("set AGE_GUI_TEST_GUI to the packaged executable")
	}
	module, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_AS_DATAFILE)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.FreeLibrary(module)
	resource, err := windows.FindResource(module, windows.CREATEPROCESS_MANIFEST_RESOURCE_ID, windows.RT_MANIFEST)
	if err != nil {
		t.Fatalf("executable manifest missing: %v", err)
	}
	manifest, err := windows.LoadResourceData(module, resource)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(manifest, []byte("Microsoft.Windows.Common-Controls")) || !bytes.Contains(manifest, []byte("6.0.0.0")) {
		t.Fatal("executable manifest does not enable Common Controls 6")
	}
}
