//go:build linux

package benchkit

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// ADR-0027 §13.4(b): a command setting a field Measured owns is refused, never silently rewired.
func TestMeasuredRefusesASetCommand(t *testing.T) {
	tests := []struct {
		name string
		set  func(*exec.Cmd)
	}{
		{"stdout", func(c *exec.Cmd) { c.Stdout = &bytes.Buffer{} }},
		{"stderr", func(c *exec.Cmd) { c.Stderr = &bytes.Buffer{} }},
		{"env", func(c *exec.Cmd) { c.Env = []string{"A=1"} }},
		{"extra files", func(c *exec.Cmd) { c.ExtraFiles = []*os.File{os.Stdin} }},
		{"sysprocattr", func(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command("true")
			tt.set(cmd)
			if _, _, err := Measured(t, cmd); !errors.Is(err, errCommandSet) {
				t.Errorf("Measured with %s set = %v, want %v", tt.name, err, errCommandSet)
			}
		})
	}
}
