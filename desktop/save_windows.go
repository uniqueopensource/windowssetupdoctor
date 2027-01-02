package main

import (
	"errors"
	"os"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	dialogs         = syscall.NewLazyDLL("comdlg32.dll")
	getSaveFileName = dialogs.NewProc("GetSaveFileNameW")
	dialogError     = dialogs.NewProc("CommDlgExtendedError")
)

// OPENFILENAMEW from commdlg.h.
type openFileName struct {
	size                         uint32
	owner, instance              uintptr
	filter, customFilter         *uint16
	maxCustomFilter, filterIndex uint32
	file                         *uint16
	maxFile                      uint32
	fileTitle                    *uint16
	maxFileTitle                 uint32
	initialDir, title            *uint16
	flags                        uint32
	fileOffset, fileExtension    uint16
	defaultExt                   *uint16
	customData, hook             uintptr
	templateName                 *uint16
	reserved                     uintptr
	reservedFlags, flagsEx       uint32
}

func chooseReportPath() (string, error) {
	const (
		ofnOverwritePrompt = 0x00000002
		ofnHideReadOnly    = 0x00000004
		ofnNoChangeDir     = 0x00000008
		ofnPathMustExist   = 0x00000800
	)
	file := make([]uint16, 32768)
	copy(file, utf16.Encode([]rune("setup-report.txt")))
	filter := utf16.Encode([]rune("Text files (*.txt)\x00*.txt\x00All files (*.*)\x00*.*\x00\x00"))
	dialog := openFileName{
		owner: app.main, title: wide("Save report"),
		filter: &filter[0], filterIndex: 1, defaultExt: wide("txt"),
		file: &file[0], maxFile: uint32(len(file)),
		flags: ofnOverwritePrompt | ofnHideReadOnly | ofnNoChangeDir | ofnPathMustExist,
	}
	dialog.size = uint32(unsafe.Sizeof(dialog))
	if ok, _, _ := getSaveFileName.Call(uintptr(unsafe.Pointer(&dialog))); ok == 0 {
		if code, _, _ := dialogError.Call(); code != 0 {
			return "", errors.New("Windows could not open the Save report dialog.")
		}
		return "", nil // Cancelled.
	}
	return syscall.UTF16ToString(file), nil
}

func saveReport(contents string, choosePath func() (string, error)) error {
	if contents == "" {
		return nil
	}
	path, err := choosePath()
	if err != nil || path == "" {
		return err
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		return errors.New("Could not save the report. Choose a writable file and try again.")
	}
	return nil
}
