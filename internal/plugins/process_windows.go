//go:build windows

package plugins

import (
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// createNoWindow prevents plugin child commands from flashing a console window.
const createNoWindow = 0x08000000

func configurePluginProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	cmd.Cancel = func() error { return stopPluginProcess(cmd) }
}

// stopPluginProcess terminates cmd and its entire Windows descendant process
// tree using a Job Object configured with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
// so timed-out plugin commands never leave orphan child processes behind.
func stopPluginProcess(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	rootPID := uint32(cmd.Process.Pid)
	pids := collectWindowsProcessTree(rootPID)

	job, err := windows.CreateJobObject(nil, nil)
	if err == nil && job != 0 {
		defer windows.CloseHandle(job)
		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		_, _ = windows.SetInformationJobObject(
			job,
			windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)),
			uint32(unsafe.Sizeof(info)),
		)
		assignedAny := false
		for _, pid := range pids {
			hProc, openErr := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
			if openErr != nil {
				continue
			}
			if windows.AssignProcessToJobObject(job, hProc) == nil {
				assignedAny = true
			} else {
				// Process may already belong to an incompatible job; terminate directly.
				_ = windows.TerminateProcess(hProc, 1)
			}
			_ = windows.CloseHandle(hProc)
		}
		if assignedAny {
			if termErr := windows.TerminateJobObject(job, 1); termErr == nil {
				return nil
			}
		}
	}

	// Fallback if Job Object creation/assignment was denied.
	for _, pid := range pids {
		if pid == rootPID {
			continue
		}
		if hProc, openErr := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); openErr == nil {
			_ = windows.TerminateProcess(hProc, 1)
			_ = windows.CloseHandle(hProc)
		}
	}
	return cmd.Process.Kill()
}

func collectWindowsProcessTree(rootPID uint32) []uint32 {
	result := []uint32{rootPID}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return result
	}
	defer windows.CloseHandle(snap)

	childrenByParent := make(map[uint32][]uint32)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err != nil {
		return result
	}
	for {
		if pe.ProcessID != 0 && pe.ProcessID != pe.ParentProcessID {
			childrenByParent[pe.ParentProcessID] = append(childrenByParent[pe.ParentProcessID], pe.ProcessID)
		}
		if err := windows.Process32Next(snap, &pe); err != nil {
			break
		}
	}

	seen := map[uint32]bool{rootPID: true}
	queue := []uint32{rootPID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, child := range childrenByParent[cur] {
			if !seen[child] {
				seen[child] = true
				result = append(result, child)
				queue = append(queue, child)
			}
		}
	}
	return result
}
