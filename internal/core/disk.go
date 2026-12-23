package core

import (
	"fmt"
	"os"
	"os/exec"
)

func createDisk(path string, gb int) error {
	// qemu-img ghi đè file cũ, nên phải kiểm tra trước
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("ổ đĩa đã tồn tại: %s", path)
	}
	out, err := exec.Command("qemu-img", "create", "-f", "qcow2", path, fmt.Sprintf("%dG", gb)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("qemu-img: %v: %s", err, out)
	}
	return nil
}
