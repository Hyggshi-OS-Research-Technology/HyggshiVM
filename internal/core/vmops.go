package core

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"libvirt.org/go/libvirt"
)

func (m *Manager) save() error { return m.cfg.save(filepath.Join(m.dir, "config.json")) }

func (m *Manager) mustBeOff(name string) error {
	return m.with(name, func(d *libvirt.Domain) error {
		on, err := d.IsActive()
		if err == nil && on {
			err = errors.New("hãy tắt VM trước")
		}
		return err
	})
}

// Clone chép toàn bộ ổ đĩa sang file qcow2 mới (không chép snapshot).
func (m *Manager) Clone(src, name string) error {
	v := m.vm(src)
	if !nameRe.MatchString(name) {
		return errors.New("tên chỉ gồm chữ không dấu, số, - và _")
	}
	if err := m.mustBeOff(src); err != nil {
		return err
	}
	dst := filepath.Join(m.dir, "disks", name+".qcow2")
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("ổ đĩa đã tồn tại: %s", dst)
	}
	if out, err := exec.Command("qemu-img", "convert", "-O", "qcow2", v.DiskPath, dst).CombinedOutput(); err != nil {
		os.Remove(dst)
		return fmt.Errorf("qemu-img: %v: %s", err, out)
	}
	v.Name, v.DiskPath, v.Existing = name, dst, true
	v.Forwards = "" // tránh trùng cổng với VM gốc
	if _, err := os.Stat(v.ISO); err != nil {
		v.ISO = ""
	}
	if err := m.Create(v); err != nil {
		os.Remove(dst)
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v = m.cfg.VMs[name]
	v.Existing = false // đĩa do app tạo, được phép xoá cùng VM
	m.cfg.VMs[name] = v
	return m.save()
}

// Rename: libvirt không cho đổi tên VM đang chạy hoặc còn snapshot.
func (m *Manager) Rename(old, name string) error {
	if !nameRe.MatchString(name) {
		return errors.New("tên chỉ gồm chữ không dấu, số, - và _")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.cfg.VMs[old]
	if !ok {
		return errors.New("không tìm thấy VM")
	}
	if err := m.with(old, func(d *libvirt.Domain) error { return d.Rename(name, 0) }); err != nil {
		return err
	}
	delete(m.cfg.VMs, old)
	v.Name = name
	m.cfg.VMs[name] = v
	return m.save()
}

func parseDomain(data string) (VM, error) {
	var d struct {
		Name   string `xml:"name"`
		Memory int    `xml:"memory"` // libvirt luôn trả về KiB
		CPUs   int    `xml:"vcpu"`
		OS     struct {
			Firmware string `xml:"firmware,attr"`
			Loader   struct {
				Type string `xml:"type,attr"`
			} `xml:"loader"`
		} `xml:"os"`
		Disks []struct {
			Device string `xml:"device,attr"`
			Driver struct {
				Type string `xml:"type,attr"`
			} `xml:"driver"`
			Source struct {
				File string `xml:"file,attr"`
			} `xml:"source"`
		} `xml:"devices>disk"`
		Video []struct {
			Model struct {
				Heads int `xml:"heads,attr"`
			} `xml:"model"`
		} `xml:"devices>video"`
		USB []struct {
			Type  string `xml:"type,attr"`
			Alias struct {
				Name string `xml:"name,attr"`
			} `xml:"alias"`
			Source struct {
				Vendor struct {
					ID string `xml:"id,attr"`
				} `xml:"vendor"`
				Product struct {
					ID string `xml:"id,attr"`
				} `xml:"product"`
			} `xml:"source"`
		} `xml:"devices>hostdev"`
	}
	if err := xml.Unmarshal([]byte(data), &d); err != nil {
		return VM{}, err
	}
	v := VM{Name: d.Name, MemoryMB: d.Memory / 1024, CPUs: d.CPUs, Existing: true,
		UEFI: d.OS.Firmware == "efi" || d.OS.Loader.Type == "pflash"}
	v.Desktop = strings.Contains(data, "<graphics type='spice'")
	v.Displays = 1
	if len(d.Video) > 0 && d.Video[0].Model.Heads > 0 {
		v.Displays = d.Video[0].Model.Heads
	}
	for _, h := range d.USB {
		if h.Type == "usb" && strings.HasPrefix(h.Alias.Name, "ua-hyggshi-usb-") &&
			h.Source.Vendor.ID != "" && h.Source.Product.ID != "" {
			v.USB += strings.TrimPrefix(h.Source.Vendor.ID, "0x") + ":" + strings.TrimPrefix(h.Source.Product.ID, "0x") + ","
		}
	}
	v.USB = strings.TrimSuffix(v.USB, ",")
	for _, x := range d.Disks {
		if x.Device == "cdrom" {
			v.ISO = x.Source.File
		} else if x.Device == "disk" && v.DiskPath == "" {
			v.DiskPath, v.Format = x.Source.File, x.Driver.Type
		}
	}
	return v, nil
}

// Import thêm các VM có sẵn trong libvirt vào danh sách của Hyggshi.
func (m *Manager) Import() error {
	all, err := m.conn.ListAllDomains(0)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range all {
		defer all[i].Free()
		x, err := all[i].GetXMLDesc(0)
		if err != nil {
			return err
		}
		v, err := parseDomain(x)
		if err != nil {
			return err
		}
		// tên lạ (dấu cách, ...) và VM không có đĩa dạng file được bỏ qua
		if _, have := m.cfg.VMs[v.Name]; have || !nameRe.MatchString(v.Name) || v.DiskPath == "" {
			continue
		}
		if _, gb, err := diskInfo(v.DiskPath); err == nil {
			v.DiskGB = gb
		}
		m.cfg.VMs[v.Name] = v
	}
	return m.save()
}
