package job

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The shell API may permanently remove a file if recycling is unavailable.
// This low-level function must therefore only be called on a disposable hard
// link, never on the original file. Its return value is true only when the
// progress sink reports a concrete item in the Recycle Bin.
func recycleDisposableLink(path string) (bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE means this thread was already initialized in the same apartment;
	// it is still successful and requires a balancing CoUninitialize.
	if err := windows.CoInitializeEx(0, 2); err != nil && !errors.Is(err, syscall.Errno(1)) {
		return false, err
	}
	defer windows.CoUninitialize()

	clsid := windows.GUID{Data1: 0x3ad05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iidOperation := windows.GUID{Data1: 0x947aab5f, Data2: 0x0a5c, Data3: 0x4c13, Data4: [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	iidItem := windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	var operation uintptr
	sink := &recycleSink{vtable: &recycleSinkVtable}
	coCreate := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	hr, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iidOperation)), uintptr(unsafe.Pointer(&operation)))
	if err := hresult(hr); err != nil {
		return false, fmt.Errorf("create shell operation: %w", err)
	}
	defer func() { comRelease(operation); runtime.KeepAlive(sink) }()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	var item uintptr
	createItem := windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
	hr, _, _ = createItem.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&item)))
	if err := hresult(hr); err != nil {
		return false, fmt.Errorf("create shell item: %w", err)
	}
	defer comRelease(item)

	// FOFX_RECYCLEONDELETE, FOFX_EARLYFAILURE, FOF_NOERRORUI,
	// FOF_NOCONFIRMATION, FOF_SILENT. The disposable link protects the source
	// even if the shell ignores the request and deletes it permanently.
	if err := comCall(operation, 5, 0x00080000|0x00100000|0x0400|0x0010|0x0004); err != nil {
		return false, fmt.Errorf("set recycle flags: %w", err)
	}
	if err := comCall(operation, 18, item, uintptr(unsafe.Pointer(sink))); err != nil {
		return false, fmt.Errorf("queue disposable link: %w", err)
	}
	performErr := comCall(operation, 21)
	var aborted int32
	abortErr := comCall(operation, 22, uintptr(unsafe.Pointer(&aborted)))
	runtime.KeepAlive(sink)
	if performErr != nil || abortErr != nil {
		return false, fmt.Errorf("perform shell operation: %w", errors.Join(performErr, abortErr))
	}
	if aborted != 0 {
		return false, errors.New("recycle operation was aborted")
	}
	if !sink.called || sink.failed || !sink.recycled {
		return false, errors.New("shell did not confirm recycling")
	}
	return true, nil
}

func hresult(hr uintptr) error {
	if uint32(hr)&0x80000000 != 0 {
		return fmt.Errorf("Windows shell error 0x%08x", uint32(hr))
	}
	return nil
}

func comCall(object uintptr, slot int, args ...uintptr) error {
	vt := *(*uintptr)(unsafe.Pointer(object))
	method := *(*uintptr)(unsafe.Pointer(vt + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	values := append([]uintptr{object}, args...)
	hr, _, _ := syscall.SyscallN(method, values...)
	return hresult(hr)
}

func comRelease(object uintptr) { _ = comCall(object, 2) }

type recycleSink struct {
	vtable   *[19]uintptr
	called   bool
	failed   bool
	recycled bool
}

var iidIUnknown = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
var iidProgressSink = windows.GUID{Data1: 0x04b0f1a7, Data2: 0x9490, Data3: 0x44bc, Data4: [8]byte{0x96, 0xe1, 0x42, 0x96, 0xa3, 0x12, 0x52, 0xe2}}

var recycleSinkVtable = [19]uintptr{
	syscall.NewCallback(func(this, iid, out uintptr) uintptr {
		if out == 0 || iid == 0 {
			return 0x80004003
		}
		id := *(*windows.GUID)(unsafe.Pointer(iid))
		if id != iidIUnknown && id != iidProgressSink {
			*(*uintptr)(unsafe.Pointer(out)) = 0
			return 0x80004002
		}
		*(*uintptr)(unsafe.Pointer(out)) = this
		return 0
	}),
	syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
	syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
	syscall.NewCallback(func(this uintptr) uintptr { return 0 }), // StartOperations
	syscall.NewCallback(func(this, result uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item, name uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item, name, result, newItem uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item, destination, name uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item, destination, name, result, newItem uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item, destination, name uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item, destination, name, result, newItem uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, item, result, newItem uintptr) uintptr {
		sink := (*recycleSink)(unsafe.Pointer(this))
		sink.called = true
		sink.failed = uint32(result)&0x80000000 != 0
		sink.recycled = newItem != 0
		return 0
	}),
	syscall.NewCallback(func(this, flags, destination, name uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, flags, destination, name, template, attributes, result, newItem uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this, total, done uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this uintptr) uintptr { return 0 }),
	syscall.NewCallback(func(this uintptr) uintptr { return 0 }),
}
