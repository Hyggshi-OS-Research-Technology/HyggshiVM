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

// diskSnapshot: op là -c (tạo), -a (khôi phục) hoặc -d (xoá).
func diskSnapshot(path, op, name string) error {
	if op == "-c" {
		old, err := diskSnapshots(path)
		if err != nil {
			return err
		}
		for _, s := range old {
			if s.Name == name {
				return fmt.Errorf("đã có snapshot tên %q", name)
			}
		}
	}
	out, err := exec.Command("qemu-img", "snapshot", op, name, path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("qemu-img: %v: %s", err, out)
	}
	return nil
}

func diskSnapshots(path string) ([]Snap, error) {
	out, err := exec.Command("qemu-img", "info", "-U", "--output=json", path).Output()
	if err != nil {
		return nil, fmt.Errorf("không đọc được snapshot: %w", err)
	}
	var i struct {
		Snapshots []struct {
			Name string `json:"name"`
			Date int64  `json:"date-sec"`
		} `json:"snapshots"`
	}
	if err := json.Unmarshal(out, &i); err != nil {
		return nil, err
	}
	var res []Snap
	for _, s := range i.Snapshots {
		res = append(res, Snap{Name: s.Name, Created: s.Date})
	}
	return res, nil
}
