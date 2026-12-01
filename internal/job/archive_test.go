package job

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"age-gui/internal/archive"
)

func TestOfficialAgeArchiveRoundTrip(t *testing.T) {
	executable := os.Getenv("AGE_GUI_TEST_AGE")
	if executable == "" {
		t.Skip("set AGE_GUI_TEST_AGE to the age executable")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "input")
	if err := os.Mkdir(input, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(input, "文書.txt"), []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	encrypted := filepath.Join(dir, "input.tar.age")
	if err := EncryptDirectory(context.Background(), executable, input, encrypted, []string{testRecipient}); err != nil {
		t.Fatal(err)
	}
	tarPath := filepath.Join(dir, "plain.tar")
	if err := Execute(context.Background(), Request{Executable: executable, Operation: Decrypt, Item: Item{Input: encrypted, Output: tarPath}, Identity: []byte(testIdentity)}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	output := filepath.Join(dir, "restored")
	if err := archive.ExtractTar(context.Background(), f, output); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(output, "文書.txt"))
	if err != nil || string(got) != "contents" {
		t.Fatalf("content %q, %v", got, err)
	}
}

func TestArchiveRejectsOutputInsideInput(t *testing.T) {
	dir := t.TempDir()
	if err := EncryptDirectory(context.Background(), "age", dir, filepath.Join(dir, "out.age"), []string{"r"}); err == nil {
		t.Fatal("accepted output inside source")
	}
}

func TestOfficialAgeStreamingExtraction(t *testing.T) {
	executable := os.Getenv("AGE_GUI_TEST_AGE")
	if executable == "" {
		t.Skip("set AGE_GUI_TEST_AGE to the age executable")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "source")
	if err := os.Mkdir(input, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(input, "file"), []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	encrypted := filepath.Join(dir, "source.tar.age")
	if err := EncryptDirectory(context.Background(), executable, input, encrypted, []string{testRecipient}); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "output")
	if err := DecryptDirectory(context.Background(), executable, encrypted, output, []byte(testIdentity), ""); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(output, "file"))
	if err != nil || string(data) != "contents" {
		t.Fatalf("%q %v", data, err)
	}
	if err := DecryptDirectory(context.Background(), executable, encrypted, output, []byte(testIdentity), ""); err == nil {
		t.Fatal("existing destination overwritten")
	}
	data, err = os.ReadFile(filepath.Join(output, "file"))
	if err != nil || string(data) != "contents" {
		t.Fatalf("destination changed: %q %v", data, err)
	}
	broken, err := os.ReadFile(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	broken[len(broken)-1] ^= 1
	corrupt := filepath.Join(dir, "corrupt.age")
	if err := os.WriteFile(corrupt, broken, 0600); err != nil {
		t.Fatal(err)
	}
	badOutput := filepath.Join(dir, "bad-output")
	if err := DecryptDirectory(context.Background(), executable, corrupt, badOutput, []byte(testIdentity), ""); err == nil {
		t.Fatal("corrupt ciphertext accepted")
	}
	if _, err := os.Stat(badOutput); !os.IsNotExist(err) {
		t.Fatalf("invalid output published: %v", err)
	}
}

func TestBatchArchiveWorkflow(t *testing.T) {
	executable := os.Getenv("AGE_GUI_TEST_AGE")
	if executable == "" {
		t.Skip("set AGE_GUI_TEST_AGE to the age executable")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "file"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	items, err := PlanArchives([]string{source, source})
	if err != nil || len(items) != 1 || !items[0].Archive {
		t.Fatalf("%v %v", items, err)
	}
	res := RunBatch(context.Background(), Request{Executable: executable, Operation: Encrypt, Recipients: []string{testRecipient}}, items, nil)
	if res[0].Status != Succeeded {
		t.Fatalf("encryption: %v", res[0].Err)
	}
	if len(res[0].ArchiveSources) != 1 || res[0].ArchiveSources[0].Path != filepath.Join(source, "file") || res[0].ArchiveSources[0].Info == nil {
		t.Fatalf("missing archived source evidence: %#v", res[0].ArchiveSources)
	}
	output := filepath.Join(dir, "restored")
	res = RunBatch(context.Background(), Request{Executable: executable, Operation: Decrypt, Identity: []byte(testIdentity)}, []Item{{Input: items[0].Output, Output: output, Archive: true}}, nil)
	if res[0].Status != Succeeded {
		t.Fatalf("decryption: %v", res[0].Err)
	}
	data, err := os.ReadFile(filepath.Join(output, "file"))
	if err != nil || string(data) != "data" {
		t.Fatalf("%q %v", data, err)
	}
}
