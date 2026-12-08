//go:build windows

package updater

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

func configureDetachedProcess(_ *exec.Cmd) {}

const (
	winCreateNoWindow     = 0x08000000
	winDetachedProcess    = 0x00000008
	winSWHide             = 0
	winProcessSynchronize = 0x00100000
	winProcessTerminate   = 0x0001
	winWaitTimeout        = 0x00000102
)

var (
	shell32DLL    = syscall.NewLazyDLL("shell32.dll")
	shellExecuteW = shell32DLL.NewProc("ShellExecuteW")
	isUserAnAdmin = shell32DLL.NewProc("IsUserAnAdmin")
)

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(winProcessSynchronize, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	ev, err := syscall.WaitForSingleObject(h, 0)
	return err == nil && ev == winWaitTimeout
}

func stopWatcherProcess(pid int) {
	if pid <= 0 {
		return
	}
	h, err := syscall.OpenProcess(winProcessTerminate, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	_ = syscall.TerminateProcess(h, 0)
}

// isWindowsDeltaEligible reports whether the running Windows binary is a writable,
// UAC-free per-user installation eligible for in-place delta executable replacement.
func isWindowsDeltaEligible() (string, bool) {
	_, needUAC := windowsUpdaterPlan()
	if needUAC {
		return "", false
	}
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return "", false
	}
	dir := cleanWinDir(filepath.Dir(exe))
	if dir == "" || isWindowsMachineInstalledDir(dir) || isWindowsUnderProgramFiles(dir) || !canWriteWindowsDir(dir) {
		return "", false
	}
	st, err := os.Stat(exe)
	if err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	return exe, true
}

func windowsDeltaSwapScript(parentPID int, stage, stagedNew, targetExe, targetVersion, readyFile, preparedFile string) string {
	return fmt.Sprintf("\xEF\xBB\xBF"+`$ErrorActionPreference = 'SilentlyContinue'
$parentPid = %d
$stage = '%s'
$stagedNew = '%s'
$targetExe = '%s'
$targetVersion = '%s'
$readyFile = '%s'
$preparedFile = '%s'

function Write-Log([string]$msg) {
    $ts = (Get-Date).ToString('yyyy-MM-ddTHH:mm:ssK')
    Write-Output "$ts [delta-win.ps1] $msg"
}

function Write-UpdateError([string]$msg) {
    Write-Log "ERROR $msg"
    try {
        New-Item -Path 'HKCU:\Software\Block' -Force -ErrorAction SilentlyContinue | Out-Null
        Set-ItemProperty -Path 'HKCU:\Software\Block' -Name 'LastUpdateError' -Value $msg -Type String -ErrorAction SilentlyContinue
    } catch {}
}

function Restore-OldExe([string]$oldPath, [string]$dstPath) {
    for ($r = 0; $r -lt 20; $r++) {
        try {
            if (Test-Path -LiteralPath $dstPath) {
                Remove-Item -LiteralPath $dstPath -Force -ErrorAction Stop
            }
            Move-Item -LiteralPath $oldPath -Destination $dstPath -Force -ErrorAction Stop
            return $true
        } catch {
            Start-Sleep -Milliseconds 150
        }
    }
    return $false
}

function Clear-StagedFiles([bool]$removeStaged) {
    Remove-Item -LiteralPath $readyFile -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $preparedFile -Force -ErrorAction SilentlyContinue
    if ($removeStaged) {
        Remove-Item -LiteralPath $stagedNew -Force -ErrorAction SilentlyContinue
    }
}

Write-Log "armed parent_pid=$parentPid target=$targetExe version=$targetVersion"
try { Wait-Process -Id $parentPid -ErrorAction SilentlyContinue } catch {}

if (Test-Path -LiteralPath (Join-Path $stage 'cancel')) {
    Write-Log "canceled before swap"
    exit 0
}
$relaunch = Test-Path -LiteralPath (Join-Path $stage 'relaunch')
if (-not (Test-Path -LiteralPath $stagedNew)) {
    Clear-StagedFiles $false
    if ($relaunch) {
        Write-UpdateError "Incremental update failed: staged executable is missing"
        try { Start-Process -FilePath $targetExe } catch {}
        exit 1
    }
    Write-Log "staged file missing; exiting"
    exit 0
}

$targetDir = Split-Path -Parent $targetExe
$localNew = "$targetExe.new"
$oldExe = "$targetExe.old"

try {
    Copy-Item -LiteralPath $stagedNew -Destination $localNew -Force -ErrorAction Stop
} catch {
    Clear-StagedFiles $true
    Write-UpdateError "Incremental update failed: unable to stage new block.exe"
    if ($relaunch) { try { Start-Process -FilePath $targetExe } catch {} }
    exit 1
}

$movedOld = $false
for ($i = 0; $i -lt 60; $i++) {
    try {
        if (Test-Path -LiteralPath $oldExe) {
            Remove-Item -LiteralPath $oldExe -Force -ErrorAction Stop
        }
        Move-Item -LiteralPath $targetExe -Destination $oldExe -Force -ErrorAction Stop
        $movedOld = $true
        break
    } catch {
        Start-Sleep -Milliseconds 250
    }
}
if (-not $movedOld) {
    Remove-Item -LiteralPath $localNew -Force -ErrorAction SilentlyContinue
    Clear-StagedFiles $true
    Write-UpdateError "Incremental update failed: unable to replace running block.exe"
    if ($relaunch) { try { Start-Process -FilePath $targetExe } catch {} }
    exit 1
}

try {
    Move-Item -LiteralPath $localNew -Destination $targetExe -Force -ErrorAction Stop
} catch {
    Remove-Item -LiteralPath $localNew -Force -ErrorAction SilentlyContinue
    [void](Restore-OldExe $oldExe $targetExe)
    Clear-StagedFiles $true
    Write-UpdateError "Incremental update failed: unable to move new block.exe into place"
    if ($relaunch) { try { Start-Process -FilePath $targetExe } catch {} }
    exit 1
}

# Best-effort update of HKCU Uninstall DisplayVersion.
try {
    $normTargetDir = $targetDir.TrimEnd('\', '/').ToLowerInvariant()
    $uninstRoot = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall'
    if (Test-Path -LiteralPath $uninstRoot) {
        Get-ChildItem -LiteralPath $uninstRoot -ErrorAction SilentlyContinue | ForEach-Object {
            if ($_.PSChildName -eq 'Block' -or $_.PSChildName -like 'Block-*') {
                $props = Get-ItemProperty -LiteralPath $_.PSPath -ErrorAction SilentlyContinue
                if ($props -and $props.InstallLocation) {
                    $loc = ([string]$props.InstallLocation).Trim().TrimEnd('\', '/').ToLowerInvariant()
                    if ($loc -eq $normTargetDir) {
                        Set-ItemProperty -LiteralPath $_.PSPath -Name 'DisplayVersion' -Value $targetVersion -ErrorAction SilentlyContinue
                    }
                }
            }
        }
    }
} catch {}

if ($relaunch) {
    try {
        $proc = Start-Process -FilePath $targetExe -WorkingDirectory $targetDir -PassThru -ErrorAction Stop
        Start-Sleep -Milliseconds 1500
        if ($proc.HasExited -and $proc.ExitCode -ne 0) {
            throw "updated block.exe exited immediately with code $($proc.ExitCode)"
        }
    } catch {
        Write-Log "WARN relaunch failed ($($_.Exception.Message)); rolling back"
        [void](Restore-OldExe $oldExe $targetExe)
        Clear-StagedFiles $true
        Write-UpdateError "Incremental update failed to launch new version and rolled back"
        try { Start-Process -FilePath $targetExe -WorkingDirectory $targetDir } catch {}
        exit 1
    }
}

Clear-StagedFiles $true
Remove-Item -LiteralPath $oldExe -Force -ErrorAction SilentlyContinue
Write-Log "delta update to v$targetVersion succeeded (relaunch=$relaunch)"
`, parentPID,
		escapePSString(stage),
		escapePSString(stagedNew),
		escapePSString(targetExe),
		escapePSString(targetVersion),
		escapePSString(readyFile),
		escapePSString(preparedFile),
	)
}

func startHiddenPowerShellScript(dataDir, stage, psScript string) (int, error) {
	installLogPath := InstallLogFilePath(dataDir)
	_ = os.MkdirAll(filepath.Dir(installLogPath), 0o755)
	logFile, _ := os.OpenFile(installLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", psScript)
	cmd.Dir = stage
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow | winDetachedProcess,
	}
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
		defer logFile.Close()
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}

// armWindowsExitUpdater starts a hidden detached PowerShell watcher for
// UAC-free per-user installs so closing or force-killing Block still applies
// the verified update silently without reopening the app.
func armWindowsExitUpdater(dataDir string, rec *VerifiedRecord) (preparedStageRecord, error) {
	if rec == nil || !rec.InPlace {
		return preparedStageRecord{}, nil
	}
	if rec.ApplyMode == ApplyModeDeltaExe {
		targetExe, ok := isWindowsDeltaEligible()
		if !ok || filepath.Base(rec.ArchivePath) != deltaWindowsStagedName {
			return preparedStageRecord{}, nil
		}
		stage := filepath.Join(updatesRoot(dataDir), "win-exit-stage")
		if err := os.MkdirAll(stage, 0o700); err != nil {
			return preparedStageRecord{}, err
		}
		_ = os.Remove(filepath.Join(stage, "cancel"))
		_ = os.Remove(filepath.Join(stage, "relaunch"))

		psScript := filepath.Join(stage, "watch.ps1")
		body := windowsDeltaSwapScript(
			os.Getpid(),
			stage,
			rec.ArchivePath,
			targetExe,
			rec.Version,
			readyRecordPath(dataDir),
			preparedRecordPath(dataDir),
		)
		if err := os.WriteFile(psScript, []byte(body), 0o600); err != nil {
			return preparedStageRecord{}, err
		}
		watcherPID, err := startHiddenPowerShellScript(dataDir, stage, psScript)
		if err != nil {
			return preparedStageRecord{}, fmt.Errorf("failed to start windows delta exit updater: %w", err)
		}
		return preparedStageRecord{
			Path:        stage,
			Bundle:      rec.ArchivePath,
			Version:     rec.Version,
			ArchivePath: rec.ArchivePath,
			SHA256:      rec.SHA256,
			ApplyMode:   ApplyModeDeltaExe,
			ParentPID:   os.Getpid(),
			WatcherPID:  watcherPID,
		}, nil
	}

	if !strings.HasSuffix(strings.ToLower(rec.ArchivePath), ".exe") {
		return preparedStageRecord{}, nil
	}
	params, needUAC := windowsUpdaterPlan()
	if needUAC {
		// Machine-wide installs need a UAC prompt; don't pop UAC unexpectedly after exit/kill.
		return preparedStageRecord{}, nil
	}
	// Strip /UPDATE so NSIS runs silently (/S /D=...) without reopening Block.
	silentParams := strings.TrimSpace(strings.Replace(params, " /UPDATE", "", 1))
	if silentParams == "" {
		silentParams = "/S"
	}

	stage := filepath.Join(updatesRoot(dataDir), "win-exit-stage")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return preparedStageRecord{}, err
	}
	_ = os.Remove(filepath.Join(stage, "cancel"))
	_ = os.Remove(filepath.Join(stage, "relaunch"))

	psScript := filepath.Join(stage, "watch.ps1")
	body := fmt.Sprintf("\xEF\xBB\xBF"+`$ErrorActionPreference = 'SilentlyContinue'
$parentPid = %d
$stage = '%s'
$installer = '%s'
$readyFile = '%s'
$preparedFile = '%s'
$silentArgs = '%s'
try { Wait-Process -Id $parentPid } catch {}
if (Test-Path (Join-Path $stage 'cancel')) { exit 0 }
if (Test-Path (Join-Path $stage 'relaunch')) { exit 0 }
if (-not (Test-Path $installer)) { exit 0 }
Remove-Item -Force -ErrorAction SilentlyContinue $readyFile, $preparedFile
Start-Process -FilePath $installer -ArgumentList $silentArgs -WindowStyle Hidden
`, os.Getpid(),
		escapePSString(stage),
		escapePSString(rec.ArchivePath),
		escapePSString(readyRecordPath(dataDir)),
		escapePSString(preparedRecordPath(dataDir)),
		escapePSString(silentParams),
	)
	if err := os.WriteFile(psScript, []byte(body), 0o600); err != nil {
		return preparedStageRecord{}, err
	}

	watcherPID, err := startHiddenPowerShellScript(dataDir, stage, psScript)
	if err != nil {
		return preparedStageRecord{}, fmt.Errorf("failed to start windows exit updater: %w", err)
	}
	return preparedStageRecord{
		Path:        stage,
		Bundle:      rec.ArchivePath,
		Version:     rec.Version,
		ArchivePath: rec.ArchivePath,
		SHA256:      rec.SHA256,
		ParentPID:   os.Getpid(),
		WatcherPID:  watcherPID,
	}, nil
}

// launchWindowsDeltaUpdater spawns a hidden detached PowerShell helper that waits for
// the running Block PID to exit, atomically swaps block.exe with automatic rollback,
// updates HKCU Uninstall DisplayVersion, and relaunches the updated binary.
func launchWindowsDeltaUpdater(dataDir string, rec *VerifiedRecord) error {
	if rec == nil || rec.ApplyMode != ApplyModeDeltaExe {
		return fmt.Errorf("invalid Windows delta update record")
	}
	targetExe, ok := isWindowsDeltaEligible()
	if !ok {
		return fmt.Errorf("current Windows installation does not support in-place delta replacement")
	}
	stage := filepath.Join(updatesRoot(dataDir), "win-exit-stage")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(stage, "cancel"))
	if err := os.WriteFile(filepath.Join(stage, "relaunch"), []byte("1\n"), 0o600); err != nil {
		return err
	}
	psScript := filepath.Join(stage, "apply-delta.ps1")
	body := windowsDeltaSwapScript(
		os.Getpid(),
		stage,
		rec.ArchivePath,
		targetExe,
		rec.Version,
		readyRecordPath(dataDir),
		preparedRecordPath(dataDir),
	)
	if err := os.WriteFile(psScript, []byte(body), 0o600); err != nil {
		return err
	}
	if _, err := startHiddenPowerShellScript(dataDir, stage, psScript); err != nil {
		return fmt.Errorf("failed to launch windows delta updater: %w", err)
	}
	return nil
}

func escapePSString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// launchWindowsUpdater starts the NSIS setup executable completely silently
// (/S /UPDATE). Per-user and writable installations update directly with zero
// UAC prompts and zero installer UI; machine-wide installs (e.g. legacy
// Program Files installs) request a single UAC prompt before Block exits and
// still install with zero installer UI.
func launchWindowsUpdater(exePath string) error {
	params, needUAC := windowsUpdaterPlan()
	if !needUAC {
		cmd := exec.Command(exePath)
		cmd.Dir = filepath.Dir(exePath)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine:       fmt.Sprintf(`"%s" %s`, exePath, params),
			HideWindow:    true,
			CreationFlags: winCreateNoWindow | winDetachedProcess,
		}
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("failed to launch silent updater: %w", err)
		}
		_ = cmd.Process.Release()
		return nil
	}

	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	dir, err := syscall.UTF16PtrFromString(filepath.Dir(exePath))
	if err != nil {
		return err
	}
	pArgs, err := syscall.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	// SW_HIDE = 0 keeps the silent installer completely invisible; ShellExecuteW returns > 32 on success.
	ret, _, callErr := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(pArgs)),
		uintptr(unsafe.Pointer(dir)),
		winSWHide,
	)
	if ret <= 32 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("failed to launch elevated updater (code %d): %w", ret, callErr)
		}
		return fmt.Errorf("failed to launch elevated updater (code %d)", ret)
	}
	return nil
}

// windowsUpdaterPlan builds silent NSIS parameters (/S /UPDATE [/ALLUSERS]
// [/D=<dir>]) and reports whether UAC elevation is required. NSIS reads /D=
// verbatim to the end of the command line, so /D= stays last and unquoted.
// Scope is determined from the executable path and Uninstall registry before
// checking uninstall.exe, so a machine-wide install (e.g. Program Files) with a
// missing uninstall.exe still requests elevation and updates in place.
func windowsUpdaterPlan() (params string, needUAC bool) {
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		if def := defaultWindowsUserInstallDir(); def != "" {
			return "/S /UPDATE /D=" + def, false
		}
		return "/S /UPDATE", false
	}
	dir := cleanWinDir(filepath.Dir(exe))
	if isWindowsMachineInstalledDir(dir) || isWindowsUnderProgramFiles(dir) {
		return "/S /UPDATE /ALLUSERS /D=" + dir, !isWindowsAdmin()
	}
	_, hasUninstErr := os.Stat(filepath.Join(dir, "uninstall.exe"))
	if hasUninstErr == nil || isWindowsUserInstalledDir(dir) {
		if !canWriteWindowsDir(dir) {
			return "/S /UPDATE /D=" + dir, !isWindowsAdmin()
		}
		return "/S /UPDATE /D=" + dir, false
	}
	// Truly standalone/portable binary with no install record and outside
	// Program Files: pass the default per-user directory explicitly so NSIS
	// never redirects into an unrelated machine-wide install without UAC.
	if def := defaultWindowsUserInstallDir(); def != "" {
		return "/S /UPDATE /D=" + def, false
	}
	return "/S /UPDATE", false
}

func defaultWindowsUserInstallDir() string {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if localAppData == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
	}
	if localAppData == "" {
		return ""
	}
	return cleanWinDir(filepath.Join(localAppData, "Programs", "Block"))
}

// consumeLastUpdateError reads and clears any error message recorded by a
// previous failed silent /UPDATE run so the restarted app can surface why the
// update did not complete.
func consumeLastUpdateError() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Block`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	val, _, err := k.GetStringValue("LastUpdateError")
	if err != nil {
		return ""
	}
	_ = k.DeleteValue("LastUpdateError")
	return strings.TrimSpace(val)
}

func cleanWinDir(dir string) string {
	dir = strings.TrimSpace(filepath.Clean(dir))
	for len(dir) > 3 && (strings.HasSuffix(dir, `\`) || strings.HasSuffix(dir, "/")) {
		dir = dir[:len(dir)-1]
	}
	return dir
}

func isWindowsAdmin() bool {
	ret, _, _ := isUserAnAdmin.Call()
	return ret != 0
}

func canWriteWindowsDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".block-update-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func isWindowsUnderDir(dir, base string) bool {
	base = strings.TrimSpace(base)
	if base == "" {
		return false
	}
	nd := strings.ToLower(cleanWinDir(dir))
	nb := strings.ToLower(cleanWinDir(base))
	return nd == nb || strings.HasPrefix(nd, nb+`\`)
}

func isWindowsUnderProgramFiles(dir string) bool {
	for _, env := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		if isWindowsUnderDir(dir, os.Getenv(env)) {
			return true
		}
	}
	return false
}

// isWindowsUserInstalledDir checks HKCU uninstall entries to detect an
// existing per-user installation even if uninstall.exe is missing.
func isWindowsUserInstalledDir(dir string) bool {
	normDir := strings.ToLower(cleanWinDir(dir))
	if normDir == "" {
		return false
	}
	uninstKey, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	names, _ := uninstKey.ReadSubKeyNames(-1)
	uninstKey.Close()
	for _, name := range names {
		if name != "Block" && !strings.HasPrefix(name, "Block-") {
			continue
		}
		k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\`+name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		loc, _, locErr := k.GetStringValue("InstallLocation")
		k.Close()
		if locErr == nil && strings.ToLower(cleanWinDir(loc)) == normDir {
			return true
		}
	}
	return false
}

// isWindowsMachineInstalledDir checks both 32-bit (NSIS) and 64-bit HKLM
// uninstall views to detect existing machine-wide installations.
func isWindowsMachineInstalledDir(dir string) bool {
	normDir := strings.ToLower(cleanWinDir(dir))
	if normDir == "" {
		return false
	}
	for _, view := range []uint32{registry.WOW64_32KEY, 0} {
		uninstKey, err := registry.OpenKey(registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS|view)
		if err != nil {
			continue
		}
		names, _ := uninstKey.ReadSubKeyNames(-1)
		uninstKey.Close()
		for _, name := range names {
			if name != "Block" && !strings.HasPrefix(name, "Block-") {
				continue
			}
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall\`+name, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			loc, _, locErr := k.GetStringValue("InstallLocation")
			k.Close()
			if locErr == nil && strings.ToLower(cleanWinDir(loc)) == normDir {
				return true
			}
		}
	}
	return false
}
