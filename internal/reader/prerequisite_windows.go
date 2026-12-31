//go:build windows && amd64

package reader

import (
	"context"
	"errors"
	"golang.org/x/sys/windows"
	"path/filepath"
	"sync/atomic"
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
	for _, name := range []string{"MSVCP140.dll", "MSVCP140_1.dll", "MSVCP140_ATOMIC_WAIT.dll", "VCRUNTIME140.dll", "VCRUNTIME140_1.dll"} {
		h, e := windows.LoadLibraryEx(filepath.Join(dir, name), 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
		if e != nil {
			s.Ready = false
			break
		}
		_ = windows.FreeLibrary(h)
	}
	return s
}

// Verify the exact reviewed Microsoft installer using Windows' native
// Authenticode trust provider. The hash pin binds the file to the independently
// verified Microsoft payload; no PowerShell version or command parser is involved.
func prerequisiteTrustPolicy(offline bool) (uint32, uint32) {
	if offline {
		// Only for the exact size/SHA256-pinned, previously prepared Microsoft
		// installer. Validate Authenticode and the trusted certificate chain without
		// contacting any service or requiring cached revocation responses.
		return windows.WTD_REVOKE_NONE, windows.WTD_DISABLE_MD2_MD4 | windows.WTD_CACHE_ONLY_URL_RETRIEVAL | windows.WTD_REVOCATION_CHECK_NONE
	}
	return windows.WTD_REVOKE_WHOLECHAIN, windows.WTD_DISABLE_MD2_MD4
}
func verifyMicrosoftSignature(ctx context.Context, path string) error {
	return verifyMicrosoftSignaturePolicy(ctx, path, false)
}
func verifyMicrosoftCachedSignature(ctx context.Context, path string) error {
	return verifyMicrosoftSignaturePolicy(ctx, path, true)
}
func verifyMicrosoftSignaturePolicy(ctx context.Context, path string, offline bool) error {
	if err := verifyPrerequisiteFile(path); err != nil {
		return ErrPrerequisiteSignature
	}
	if ctx.Err() != nil {
		return ErrPrerequisiteCancelled
	}
	done := make(chan error, 1)
	go func() {
		file, err := windows.UTF16PtrFromString(path)
		if err != nil {
			done <- ErrPrerequisiteSignature
			return
		}
		revocation, flags := prerequisiteTrustPolicy(offline)
		info := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: file}
		data := windows.WinTrustData{Size: uint32(unsafe.Sizeof(windows.WinTrustData{})), UIChoice: windows.WTD_UI_NONE,
			RevocationChecks: revocation, UnionChoice: windows.WTD_CHOICE_FILE,
			StateAction: windows.WTD_STATEACTION_VERIFY, UIContext: windows.WTD_UICONTEXT_INSTALL,
			ProvFlags: flags, FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&info)}
		err = windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
		data.StateAction = windows.WTD_STATEACTION_CLOSE
		closeErr := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
		if err != nil || closeErr != nil {
			done <- ErrPrerequisiteSignature
			return
		}
		done <- nil
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ErrPrerequisiteCancelled
	}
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
	return runPrerequisiteWithVerifier(ctx, path, cleanup, verifyMicrosoftSignature)
}
func runCachedPrerequisiteInstaller(ctx context.Context, path string, cleanup func()) (bool, error) {
	return runPrerequisiteWithVerifier(ctx, path, cleanup, verifyMicrosoftCachedSignature)
}
func runPrerequisiteWithVerifier(ctx context.Context, path string, cleanup func(), verify func(context.Context, string) error) (bool, error) {
	if e := verifyPrerequisiteFile(path); e != nil {
		return false, e
	}
	if e := verify(ctx, path); e != nil {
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
