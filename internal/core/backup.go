package core

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const backupManifest = "vm.json"
const backupDisk = "disk.qcow2"

type backupFile struct {
	Version int `json:"version"`
	VM      VM  `json:"vm"`
}

// Export writes a portable gzip/tar backup containing the VM settings and disk.
// The VM must be stopped so the exported disk is consistent.
func (m *Manager) Export(name, target string) error {
	v := m.vm(name)
	if v.Name == "" {
		return errors.New("không tìm thấy VM")
	}
	if err := m.mustBeOff(name); err != nil {
		return err
	}
	if target == "" || filepath.Clean(target) == filepath.Clean(v.DiskPath) {
		return errors.New("đường dẫn gói backup không hợp lệ")
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("file đã tồn tại: %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if v.Format != "qcow2" && v.Format != "raw" {
		return fmt.Errorf("định dạng ổ đĩa %q chưa được hỗ trợ để export", v.Format)
	}
	flat, err := os.CreateTemp(filepath.Dir(target), ".hyggshi-export-*.qcow2")
	if err != nil {
		return err
	}
	flatPath := flat.Name()
	if err := flat.Close(); err != nil {
		os.Remove(flatPath)
		return err
	}
	if err := os.Remove(flatPath); err != nil {
		return err
	}
	defer os.Remove(flatPath)
	if out, err := exec.Command("qemu-img", "convert", "-O", "qcow2", v.DiskPath, flatPath).CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-img convert: %v: %s", err, out)
	}
	v.DiskPath = backupDisk
	v.Format = "qcow2"
	// ISO paths are host-specific, so a backup does not claim to carry them.
	v.ISO = ""
	v.Existing = true
	manifest, err := json.Marshal(backupFile{Version: 1, VM: v})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(tmp)
		}
	}()
	gz := gzip.NewWriter(f)
	tarw := tar.NewWriter(gz)
	write := func(name string, data io.Reader, size int64) error {
		if err := tarw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: size, ModTime: time.Now()}); err != nil {
			return err
		}
		_, err := io.Copy(tarw, data)
		return err
	}
	if err := write(backupManifest, strings.NewReader(string(manifest)), int64(len(manifest))); err != nil {
		return err
	}
	disk, err := os.Open(flatPath)
	if err != nil {
		return err
	}
	st, err := disk.Stat()
	if err != nil {
		disk.Close()
		return err
	}
	if err := write(backupDisk, disk, st.Size()); err != nil {
		disk.Close()
		return err
	}
	if err := disk.Close(); err != nil {
		return err
	}
	if err := tarw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Link(tmp, target); err != nil {
		return err
	}
	if err := os.Remove(tmp); err != nil {
		return err
	}
	ok = true
	return nil
}

// ImportBackup installs a backup under a new VM name.
func (m *Manager) ImportBackup(source, name string) error {
	if !nameRe.MatchString(name) {
		return errors.New("tên chỉ gồm chữ không dấu, số, - và _")
	}
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("gói backup không hợp lệ: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var manifest backupFile
	diskPath := ""
	defer func() {
		if diskPath != "" {
			os.Remove(diskPath)
		}
	}()
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || (h.Name != backupManifest && h.Name != backupDisk) || seen[h.Name] {
			return errors.New("gói backup chứa mục không hợp lệ")
		}
		seen[h.Name] = true
		if h.Size < 0 || h.Size > 1<<40 || (h.Name == backupManifest && h.Size > 1<<20) {
			return errors.New("mục trong gói backup có kích thước không hợp lệ")
		}
		switch h.Name {
		case backupManifest:
			b, err := io.ReadAll(io.LimitReader(tr, 1<<20))
			if err != nil {
				return err
			}
			if err := json.Unmarshal(b, &manifest); err != nil {
				return fmt.Errorf("manifest backup không hợp lệ: %w", err)
			}
		case backupDisk:
			tmp, err := os.CreateTemp(filepath.Join(m.dir, "disks"), ".import-*.qcow2")
			if err != nil {
				return err
			}
			diskPath = tmp.Name()
			n, copyErr := io.CopyN(tmp, tr, h.Size)
			closeErr := tmp.Close()
			if copyErr != nil || closeErr != nil || n != h.Size {
				if copyErr != nil {
					return copyErr
				}
				if closeErr != nil {
					return closeErr
				}
				return errors.New("ổ đĩa trong backup bị thiếu dữ liệu")
			}
		}
	}
	if manifest.Version != 1 || !seen[backupManifest] || !seen[backupDisk] {
		return errors.New("gói backup thiếu manifest hoặc ổ đĩa")
	}
	v := manifest.VM
	if v.Name == "" || v.Format == "" {
		return errors.New("thông tin VM trong backup không đầy đủ")
	}
	v.Name = name
	v.DiskPath = filepath.Join(m.dir, "disks", name+".qcow2")
	v.Format = "qcow2"
	v.Existing = true
	if err := checkResources(v.MemoryMB, v.CPUs); err != nil {
		return err
	}
	if diskPath == "" {
		return errors.New("backup không có ổ đĩa")
	}
	if _, err := os.Stat(v.DiskPath); err == nil {
		return fmt.Errorf("ổ đĩa đã tồn tại: %s", v.DiskPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(diskPath, v.DiskPath); err != nil {
		return err
	}
	diskPath = v.DiskPath
	if err := m.Create(v); err != nil {
		os.Remove(v.DiskPath)
		return err
	}
	diskPath = "" // the registered VM now owns the file
	m.mu.Lock()
	defer m.mu.Unlock()
	v = m.cfg.VMs[name]
	v.Existing = false
	m.cfg.VMs[name] = v
	if err := m.save(); err != nil {
		return err
	}
	return nil
}
