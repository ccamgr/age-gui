package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Public test key from age's encrypted_keys CLI fixture. Passphrase: password.
const encryptedTestSSHKey = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAACmFlczI1Ni1jdHIAAAAGYmNyeXB0AAAAGAAAABCuvb97i7
U6Dz4+4SaF3kK1AAAAEAAAAAEAAAAzAAAAC3NzaC1lZDI1NTE5AAAAIKaVctg4/hmFbfof
Tv+yrC2IweO/Dd2AVDijFpaMO9fmAAAAoMO7yEnisRmzFdiExNt3XTYuLdP9m3jgOCroiF
TtBhh1lAB2qggzWExMRP3Ak8+AloXEcWiACwBYnqwxhQMh0RDCDKC/H/4SXO+ds4HFWil+
4bGF9wYZFU7IEjIK91CPGJ6YoWPn9dSdEjjbuCJtOMwHsysGyw5n/qSFPmSAPmA4YL2OzM
WFOJ5gB5o1LKZkDTcdt7kPziIoVd5QkqpnYsE=
-----END OPENSSH PRIVATE KEY-----
`
const encryptedTestSSHPublic = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKaVctg4/hmFbfofTv+yrC2IweO/Dd2AVDijFpaMO9fm"

// A public test-only age identity, encrypted with the fixture password.
const encryptedTestAgeIdentity = `-----BEGIN AGE ENCRYPTED FILE-----
YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IHNjcnlwdCBDWFpkQ3hvKzF0YUhnUis2
SDZZYlZ3IDE4ClZvOFhyQXB1V0dwVFFIeWh6ZEhKbURvYjJ0YURVWmwxbkRvQUM3
b2Q5MTgKLS0tIElmZjE3SnFuM1JVTVR2WThoeE1oWWpia0RldDRzRE9FdDVQRHU4
b3UxeW8KKkT8cQbYU6+5pRDJjoy5nX2cPEyB9aPrdS0wXEiI5JHEf9dkB+yynk1R
vst0qUZsddeC1m9PKyuE2xSDZSSt1+p6s5zuQWGdUspQfO/+DeA0+V7XI/Uv09mH
zv1RQ6Mj3OMVYba2wY5JBd0=
-----END AGE ENCRYPTED FILE-----
`

type consoleInputRecord struct {
	EventType    uint16
	Padding      uint16
	KeyDown      int32
	Repeat       uint16
	VirtualKey   uint16
	ScanCode     uint16
	Character    uint16
	ControlState uint32
}

// This opt-in test attaches to the disposable child age process's console and
// supplies only the public fixture password. It never touches a user console.
func TestProtectedIdentityConsole(t *testing.T) {
	testProtectedIdentityConsole(t, encryptedTestSSHKey, encryptedTestSSHPublic)
}

func TestProtectedAgeIdentityConsole(t *testing.T) {
	testProtectedIdentityConsole(t, encryptedTestAgeIdentity, "age1xmwwc06ly3ee5rytxm9mflaz2u56jjj36s0mypdrwsvlul66mv4q47ryef")
}

func testProtectedIdentityConsole(t *testing.T, key, recipient string) {
	t.Helper()
	age := os.Getenv("AGE_GUI_TEST_AGE")
	if age == "" || os.Getenv("AGE_GUI_TEST_CONSOLE") != "1" {
		t.Skip("set AGE_GUI_TEST_AGE and AGE_GUI_TEST_CONSOLE=1")
	}
	dir := t.TempDir()
	identity, plain, encrypted, restored := filepath.Join(dir, "identity"), filepath.Join(dir, "plain"), filepath.Join(dir, "encrypted.age"), filepath.Join(dir, "restored")
	if err := os.WriteFile(identity, []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, []byte("protected identity"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Execute(context.Background(), Request{Executable: age, Operation: Encrypt, Item: Item{Input: plain, Output: encrypted}, Recipients: []string{recipient}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Execute(ctx, Request{Executable: age, Operation: Decrypt, Item: Item{Input: encrypted, Output: restored}, IdentityFile: identity})
	}()
	pid, err := findAgeChild(ctx, uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	if err := sendFixturePassword(ctx, pid); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(restored)
	if err != nil || string(data) != "protected identity" {
		t.Fatalf("wrong output: %q %v", data, err)
	}
}

func findAgeChild(ctx context.Context, parent uint32) (uint32, error) {
	for ctx.Err() == nil {
		snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
		if err != nil {
			return 0, err
		}
		entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
		for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
			if entry.ParentProcessID == parent && strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "age.exe") {
				_ = windows.CloseHandle(snapshot)
				return entry.ProcessID, nil
			}
		}
		_ = windows.CloseHandle(snapshot)
		time.Sleep(100 * time.Millisecond)
	}
	return 0, ctx.Err()
}

func sendFixturePassword(ctx context.Context, pid uint32) error {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	free, attach := kernel.NewProc("FreeConsole"), kernel.NewProc("AttachConsole")
	free.Call()
	attached := false
	for ctx.Err() == nil {
		ok, _, _ := attach.Call(uintptr(pid))
		if ok != 0 {
			attached = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !attached {
		return errors.New("could not attach to test console")
	}
	defer free.Call()
	name, _ := windows.UTF16PtrFromString("CONIN$")
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var records []consoleInputRecord
	for _, c := range "password\r" {
		vk := uint16(c)
		if c >= 'a' && c <= 'z' {
			vk = uint16(c - 'a' + 'A')
		}
		records = append(records, consoleInputRecord{EventType: 1, KeyDown: 1, Repeat: 1, VirtualKey: vk, Character: uint16(c)})
	}
	var written uint32
	ok, _, callErr := kernel.NewProc("WriteConsoleInputW").Call(uintptr(h), uintptr(unsafe.Pointer(&records[0])), uintptr(len(records)), uintptr(unsafe.Pointer(&written)))
	if ok == 0 || written != uint32(len(records)) {
		return errors.New("could not send fixture password to console: " + callErr.Error())
	}
	return nil
}
