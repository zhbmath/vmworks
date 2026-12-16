//go:build !windows

package agent

import (
	"os"
	"os/exec"
	"sync"

	"github.com/creack/pty"
)

// shell 是一个带伪终端的 shell 进程。
type shell struct {
	cmd  *exec.Cmd
	f    *os.File
	once sync.Once
}

func startShell(name string, cols, rows int) (*shell, error) {
	path := name
	if path == "" {
		path = defaultShell()
	}
	args := []string{}
	if path == "/bin/bash" {
		args = []string{"-l"}
	}
	cmd := exec.Command(path, args...)
	cmd.Env = append(os.Environ(),
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"LANG=C.UTF-8",
	)
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, err
	}
	return &shell{cmd: cmd, f: f}, nil
}

func defaultShell() string {
	for _, sh := range []string{"/bin/bash", "/bin/sh"} {
		if _, err := os.Stat(sh); err == nil {
			return sh
		}
	}
	return "/bin/sh"
}

func (s *shell) Read(p []byte) (int, error)  { return s.f.Read(p) }
func (s *shell) Write(p []byte) (int, error) { return s.f.Write(p) }

func (s *shell) Resize(cols, rows int) error {
	return pty.Setsize(s.f, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func (s *shell) Close() error {
	s.once.Do(func() {
		_ = s.f.Close()
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		_ = s.cmd.Wait()
	})
	return nil
}
