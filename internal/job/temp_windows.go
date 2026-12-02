package job

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

// Create the directory with its protected ACL in the same operation as creation.
func privateTempDir() (string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)")
	if err != nil {
		return "", err
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	for i := 0; i < 10; i++ {
		var b [16]byte
		if _, err = rand.Read(b[:]); err != nil {
			return "", err
		}
		path := filepath.Join(os.TempDir(), "age-gui-"+hex.EncodeToString(b[:]))
		name, e := windows.UTF16PtrFromString(path)
		if e != nil {
			return "", e
		}
		e = windows.CreateDirectory(name, &sa)
		if e == nil {
			return path, nil
		}
		if !os.IsExist(e) {
			return "", e
		}
	}
	return "", fmt.Errorf("cannot create private temporary directory")
}
