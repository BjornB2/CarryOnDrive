package library

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Node waits on stdin until its private Windows job is installed. On normal
// pause EOF signals graceful cancellation. On worker failure closing the job
// also reaps any Ollama runners and SQLite child processes left in that job.
func startIndexWorker(cmd *exec.Cmd) (interrupt, release func(), err error) {
	cmd.SysProcAttr.HideWindow = true
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			windows.CloseHandle(job)
		}
	}()
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return nil, nil, err
	}
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	cmd.Env = append(cmd.Env, "CARRYON_INDEX_JOB=1")
	if err = cmd.Start(); err != nil {
		pipe.Close()
		return nil, nil, err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	if err == nil {
		_, err = pipe.Write([]byte("start\n"))
	}
	if err != nil {
		pipe.Close()
		cmd.Process.Kill()
		cmd.Wait()
		return nil, nil, err
	}
	return func() { pipe.Close() }, func() { pipe.Close(); windows.CloseHandle(job) }, nil
}
