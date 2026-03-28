package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/james/node-port-manager/internal/process"
)

func TestKillProcessIntegration(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("integration test is Windows-only")
	}

	child := startLongRunningProcess(t)
	service := process.NewService()

	result := service.Kill(int32(child.Process.Pid))
	if !result.Killed {
		t.Fatalf("Kill() Killed = %v, want true; result=%+v", result.Killed, result)
	}
	if result.Status != "terminated" {
		t.Fatalf("Kill() Status = %q, want %q", result.Status, "terminated")
	}

	waitForProcessExit(t, child, 5*time.Second)
}

func startLongRunningProcess(t *testing.T) *exec.Cmd {
	t.Helper()

	powershellPath := findPowerShellExecutable(t)
	cmd := exec.Command(powershellPath, "-NoProfile", "-NonInteractive", "-Command", "Start-Sleep -Seconds 300")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if err := cmd.Start(); err != nil {
		t.Fatalf("cmd.Start() error = %v", err)
	}

	t.Cleanup(func() {
		terminateProcess(cmd)
	})

	return cmd
}

func waitForProcessExit(t *testing.T, cmd *exec.Cmd, timeout time.Duration) {
	t.Helper()

	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
		return
	case <-time.After(timeout):
		t.Fatalf("process %d did not exit within %s", cmd.Process.Pid, timeout)
	}
}

func terminateProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func findPowerShellExecutable(t *testing.T) string {
	t.Helper()

	if windir := os.Getenv("WINDIR"); windir != "" {
		path := filepath.Join(windir, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	if path, err := exec.LookPath("powershell.exe"); err == nil {
		return path
	}

	t.Fatal("powershell.exe not found")
	return ""
}
