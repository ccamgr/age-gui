package job

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Public test fixture from age's own CLI tests; not used for real secrets.
const testRecipient = "age1xmwwc06ly3ee5rytxm9mflaz2u56jjj36s0mypdrwsvlul66mv4q47ryef"
const testIdentity = "AGE-SECRET-KEY-1EGTZVFFV20835NWYV6270LXYVK2VKNX2MMDKWYKLMGR48UAWX40Q2P2LM0\n"
const secondTestRecipient = "age15w9kgvgggmfra4sz6vk39kz4mveuq2sfv5vmcu090y0k2sluepaqv7z2fv"
const secondTestIdentity = "AGE-SECRET-KEY-18J6FVYJE2AFSJ0RPH6M29GMUU62UVRSCNWUJZSGETH6R38Q5AZ3S2DHAZ9\n"

func TestOfficialAgeMultipleRecipients(t *testing.T) {
	executable := os.Getenv("AGE_GUI_TEST_AGE")
	if executable == "" {
		t.Skip("set AGE_GUI_TEST_AGE to the age executable")
	}
	dir := t.TempDir()
	input, encrypted := filepath.Join(dir, "input"), filepath.Join(dir, "input.age")
	if err := os.WriteFile(input, []byte("multiple recipients"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Execute(context.Background(), Request{Executable: executable, Operation: Encrypt, Item: Item{Input: input, Output: encrypted}, Recipients: []string{testRecipient, secondTestRecipient}}); err != nil {
		t.Fatal(err)
	}
	for i, identity := range []string{testIdentity, secondTestIdentity} {
		output := filepath.Join(dir, []string{"first", "second"}[i])
		if err := Execute(context.Background(), Request{Executable: executable, Operation: Decrypt, Item: Item{Input: encrypted, Output: output}, Identity: []byte(identity)}); err != nil {
			t.Fatalf("recipient %d: %v", i, err)
		}
		data, err := os.ReadFile(output)
		if err != nil || string(data) != "multiple recipients" {
			t.Fatalf("recipient %d output: %q %v", i, data, err)
		}
	}
}

func TestOfficialAgeRoundTrip(t *testing.T) {
	executable := os.Getenv("AGE_GUI_TEST_AGE")
	if executable == "" {
		t.Skip("set AGE_GUI_TEST_AGE to the age executable")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "日本語.txt")
	encrypted := input + ".age"
	decrypted := filepath.Join(dir, "復号.txt")
	plaintext := []byte("age GUI interoperability\n")
	if err := os.WriteFile(input, plaintext, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Execute(context.Background(), Request{Executable: executable, Operation: Encrypt, Item: Item{Input: input, Output: encrypted}, Recipients: []string{testRecipient}}); err != nil {
		t.Fatal(err)
	}
	if err := Execute(context.Background(), Request{Executable: executable, Operation: Decrypt, Item: Item{Input: encrypted, Output: decrypted}, Identity: []byte(testIdentity)}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(decrypted)
	if err != nil || string(got) != string(plaintext) {
		t.Fatalf("round trip: %q, %v", got, err)
	}
	identityPath := filepath.Join(dir, "identity.txt")
	if err := os.WriteFile(identityPath, []byte(testIdentity), 0600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "identity-file.txt")
	if err := Execute(context.Background(), Request{Executable: executable, Operation: Decrypt, Item: Item{Input: encrypted, Output: other}, IdentityFile: identityPath}); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(other)
	if err != nil || string(got) != string(plaintext) {
		t.Fatalf("identity file round trip: %q, %v", got, err)
	}
}
