package core

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type VM struct {
	Name     string `json:"name"`
	MemoryMB int    `json:"memory_mb"`
	CPUs     int    `json:"cpus"`
	DiskGB   int    `json:"disk_gb"`
	DiskPath string `json:"disk_path"`
	ISO      string `json:"iso,omitempty"`
	Format   string `json:"format,omitempty"`
	UEFI     bool   `json:"uefi,omitempty"`
	Desktop  bool   `json:"desktop,omitempty"` // SPICE: âm thanh, clipboard
	Forwards string `json:"forwards,omitempty"`
	Displays int    `json:"displays,omitempty"`
	USB      string `json:"usb,omitempty"` // danh sách vendor:product
	Existing bool   `json:"existing,omitempty"`
}

type Config struct {
	URI string        `json:"uri"`
	VMs map[string]VM `json:"vms"`
}

func dataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(home, ".local", "share", "hyggshi-vm")
	return d, os.MkdirAll(filepath.Join(d, "disks"), 0o755)
}

func loadConfig(path string) (Config, error) {
	c := Config{URI: "qemu:///session", VMs: map[string]VM{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(b, &c)
	if c.VMs == nil {
		c.VMs = map[string]VM{}
	}
	return c, err
}

func (c Config) save(path string) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
