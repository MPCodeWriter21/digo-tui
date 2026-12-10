//go:build windows

package trash

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

const (
	foDelete           = 0x0003
	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoConfirmMKPath = 0x0200
	fofNoErrorUI       = 0x0400
)

var shFileOperation = syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")

type shFileOp struct {
	hwnd                 syscall.Handle
	function             uint32
	from                 *uint16
	to                   *uint16
	flags                uint16
	anyOperationsAborted int32
	nameMappings         uintptr
	progressTitle        *uint16
}

// trashPath moves a path to the Recycle Bin through the Windows shell.
func trashPath(path string) error {
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // double-NUL terminated list

	operation := shFileOp{
		function: foDelete,
		from:     &from[0],
		flags:    fofAllowUndo | fofSilent | fofNoConfirmation | fofNoConfirmMKPath | fofNoErrorUI,
	}
	result, _, _ := shFileOperation.Call(uintptr(unsafe.Pointer(&operation)))
	if result != 0 {
		return fmt.Errorf("SHFileOperationW failed with code %d", result)
	}
	if operation.anyOperationsAborted != 0 {
		return errors.New("recycle operation was aborted")
	}
	return nil
}
