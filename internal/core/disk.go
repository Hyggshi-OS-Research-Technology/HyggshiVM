package core

import (
	"encoding/json"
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

func diskInfo(path string) (string, int, error) {
	out, err := exec.Command("qemu-img", "info", "--output=json", path).Output()
	if err != nil {
		return "", 0, fmt.Errorf("không đọc được ổ đĩa %q (đang được VM khác dùng?): %w", path, err)
	}
	var i struct {
		Format string `json:"format"`
		Size   int64  `json:"virtual-size"`
	}
	err = json.Unmarshal(out, &i)
	return i.Format, int(i.Size >> 30), err
}
