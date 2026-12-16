//go:build windows

package agent

import (
	"bytes"
	"io"
	"os/exec"
	"sync"
)

// shell 在 Windows 上以管道方式运行 shell（无伪终端）。
type shell struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	once   sync.Once
}

func startShell(name string, cols, rows int) (*shell, error) {
	if name == "" {
		name = "cmd.exe"
	}
	cmd := exec.Command(name)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &shell{cmd: cmd, stdin: stdin, stdout: stdout}, nil
}

func defaultShell() string { return "cmd.exe" }

func (s *shell) Read(p []byte) (int, error) { return s.stdout.Read(p) }

// Write 把终端换行统一成 \n：Windows 管道模式下 cmd.exe 不接受单独的 \r。
func (s *shell) Write(p []byte) (int, error) {
	norm := bytes.ReplaceAll(p, []byte("\r\n"), []byte("\n"))
	norm = bytes.ReplaceAll(norm, []byte("\r"), []byte("\n"))
	if _, err := s.stdin.Write(norm); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *shell) Resize(cols, rows int) error { return nil }

func (s *shell) Close() error {
	s.once.Do(func() {
		_ = s.stdin.Close()
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		_ = s.cmd.Wait()
	})
	return nil
}
