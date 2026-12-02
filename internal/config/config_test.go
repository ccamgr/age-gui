package config

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOfficialRecipientValidation(t *testing.T) {
	executable := os.Getenv("AGE_GUI_TEST_AGE")
	if executable == "" {
		t.Skip("set AGE_GUI_TEST_AGE to the age executable")
	}
	valid := "age1xmwwc06ly3ee5rytxm9mflaz2u56jjj36s0mypdrwsvlul66mv4q47ryef"
	if err := CheckRecipient(context.Background(), executable, valid); err != nil {
		t.Fatalf("valid recipient: %v", err)
	}
	if err := CheckRecipient(context.Background(), executable, "age1invalid"); err == nil {
		t.Fatal("invalid recipient accepted")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app", "settings.json")
	want := Settings{Version: 1, Recipients: []Recipient{{Name: "家族", Key: "age1example", Enabled: true, Default: true}}}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v", got, err)
	}
	if !reflect.DeepEqual(got.Defaults(), []string{"age1example"}) {
		t.Fatal("wrong default")
	}
}

func TestRejectInvalidSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"identity":"secret"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unknown sensitive field accepted")
	}
	s := Settings{Version: 1, Recipients: []Recipient{{Name: "name", Key: "key", Default: true}}}
	if err := Save(path, s); err == nil {
		t.Fatal("disabled default accepted")
	}
}

func TestOptionsPersistAlongsideRecipients(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	want := Settings{Version: 1, Recipients: []Recipient{{Name: "example", Key: "age1example", Enabled: true, Default: true}}, Options: Options{Archive: true, DeleteAfterEncrypt: true, DeleteAfterDecrypt: true, PermanentDelete: true}}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Options != want.Options || len(got.Recipients) != 1 || got.Recipients[0] != want.Recipients[0] {
		t.Fatalf("settings did not round trip: %#v", got)
	}
}
