//go:build windows && amd64

package reader

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var prerequisiteActive atomic.Bool

func platformPrerequisite() PrerequisiteStatus {
	s := PrerequisiteStatus{Required: true, Ready: true, Running: prerequisiteActive.Load()}
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		s.Ready = false
		return s
	}
	for _, name := range []string{"MSVCP140.dll", "VCRUNTIME140.dll", "VCRUNTIME140_1.dll"} {
		h, e := windows.LoadLibraryEx(filepath.Join(dir, name), 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
		if e != nil {
			s.Ready = false
			break
		}
		_ = windows.FreeLibrary(h)
	}
	return s
}
func encodedPowerShell(script string) string {
	text := utf16.Encode([]rune(script))
	b := make([]byte, len(text)*2)
	for i, c := range text {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	return base64.StdEncoding.EncodeToString(b)
}
func verifyMicrosoftSignature(ctx context.Context, path string) error {
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return ErrPrerequisiteSignature
	}
	// Use the OS copy rather than PATH/current-directory resolution. The literal
	// path is not a command, and the script emits no certificate/path diagnostics.
	script := "$ErrorActionPreference='Stop'; $s=Get-AuthenticodeSignature -LiteralPath '" + strings.ReplaceAll(path, "'", "''") + "'; if($s.Status -ne 'Valid' -or $s.SignerCertificate.Subject -notmatch '(^|,\\s*)CN=Microsoft Corporation(,|$)'){exit 1}; exit 0"
	check, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(check, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodedPowerShell(script))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Run() != nil {
		return ErrPrerequisiteSignature
	}
	return nil
}

type shellExecuteInfo struct {
	Size                              uint32
	Mask                              uint32
	Window                            windows.Handle
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          windows.Handle
	IDList                            uintptr
	Class                             *uint16
	ClassKey                          windows.Handle
	HotKey                            uint32
	Icon                              windows.Handle
	Process                           windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

func runPrerequisiteInstaller(ctx context.Context, path string, cleanup func()) (bool, error) {
	if e := verifyPrerequisiteFile(path); e != nil {
		return false, e
	}
	if e := verifyMicrosoftSignature(ctx, path); e != nil {
		return false, e
	}
	if ctx.Err() != nil {
		return false, ErrPrerequisiteCancelled
	}
	if !prerequisiteActive.CompareAndSwap(false, true) {
		return false, ErrPrerequisiteBusy
	}
	transferred := false
	defer func() {
		if !transferred {
			prerequisiteActive.Store(false)
		}
	}()
	verb, _ := windows.UTF16PtrFromString("runas")
	file, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return false, ErrPrerequisiteInstall
	}
	args, _ := windows.UTF16PtrFromString("/install /norestart")
	cwd, _ := windows.UTF16PtrFromString(filepath.Dir(path))
	info := shellExecuteInfo{Mask: 0x40 | 0x100, Verb: verb, File: file, Parameters: args, Directory: cwd, Show: 1}
	info.Size = uint32(unsafe.Sizeof(info))
	type launchResult struct {
		process windows.Handle
		err     error
	}
	launched := make(chan launchResult, 1)
	go func() {
		ok, _, callErr := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
		if ok == 0 || info.Process == 0 {
			if errors.Is(callErr, windows.ERROR_CANCELLED) {
				launched <- launchResult{err: ErrPrerequisiteCancelled}
			} else {
				launched <- launchResult{err: ErrPrerequisiteInstall}
			}
			return
		}
		launched <- launchResult{process: info.Process}
	}()
	select {
	case result := <-launched:
		if result.err != nil {
			return false, result.err
		}
		info.Process = result.process
	case <-ctx.Done():
		// The consent prompt belongs to Windows and is not forcibly dismissed.
		// Do not make closing the library wait for a user to answer that prompt.
		transferred = true
		go func() {
			result := <-launched
			if result.process == 0 {
				prerequisiteActive.Store(false)
				cleanup()
				return
			}
			finishPrerequisiteProcess(result.process, cleanup)
		}()
		return false, ErrPrerequisiteContinuing
	}
	defer func() {
		if !transferred {
			_ = windows.CloseHandle(info.Process)
		}
	}()
	for {
		event, e := windows.WaitForSingleObject(info.Process, 100)
		if e != nil {
			transferred = true
			go finishPrerequisiteProcess(info.Process, cleanup)
			return false, ErrPrerequisiteContinuing
		}
		if event == windows.WAIT_OBJECT_0 {
			var code uint32
			if windows.GetExitCodeProcess(info.Process, &code) != nil {
				return false, ErrPrerequisiteInstall
			}
			switch code {
			case 0:
				return false, nil
			case 3010:
				return true, nil
			case 1223:
				return false, ErrPrerequisiteCancelled
			default:
				return false, ErrPrerequisiteInstall
			}
		}
		if event != uint32(windows.WAIT_TIMEOUT) {
			transferred = true
			go finishPrerequisiteProcess(info.Process, cleanup)
			return false, ErrPrerequisiteContinuing
		}
		if ctx.Err() != nil {
			// Closing CarryOnDrive/offline mode must not interrupt a privileged Windows
			// system installation. Keep a waiter only for temporary-file cleanup.
			transferred = true
			go finishPrerequisiteProcess(info.Process, cleanup)
			return false, ErrPrerequisiteContinuing
		}
	}
}

// A detached elevated installer owns its lifetime. Only confirmed process exit
// permits removing its temporary executable; no timeout ever deletes live files.
func finishPrerequisiteProcess(h windows.Handle, cleanup func()) {
	event, err := windows.WaitForSingleObject(h, windows.INFINITE)
	_ = windows.CloseHandle(h)
	if err == nil && event == windows.WAIT_OBJECT_0 {
		prerequisiteActive.Store(false)
		cleanup()
	}
}
