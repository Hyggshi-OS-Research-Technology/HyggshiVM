package core

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"libvirt.org/go/libvirt"
)

type Snap struct {
	XMLName xml.Name `xml:"domainsnapshot"`
	Name    string   `xml:"name,omitempty"`
	Desc    string   `xml:"description,omitempty"`
	Created int64    `xml:"creationTime,omitempty"`
}

// snapshotXML đặt tên theo thời gian đến mili giây nếu người dùng bỏ trống.
func snapshotXML(name, desc string, now time.Time) (string, error) {
	if name = strings.TrimSpace(name); name == "" {
		name = strings.Replace(now.Format("20060102-150405.000"), ".", "-", 1)
	}
	var b bytes.Buffer
	err := xml.NewEncoder(&b).Encode(Snap{Name: name, Desc: desc})
	return b.String(), err
}

func (m *Manager) CreateSnapshot(vm, name, desc string) error {
	x, err := snapshotXML(name, desc, time.Now())
	if err != nil {
		return err
	}
	if m.isUEFI(vm) {
		var s Snap
		if err := xml.Unmarshal([]byte(x), &s); err != nil {
			return err
		}
		return m.offline(vm, "-c", s.Name)
	}
	return m.with(vm, func(d *libvirt.Domain) error {
		s, err := d.CreateSnapshotXML(x, 0)
		if err != nil {
			return err
		}
		return s.Free()
	})
}

func (m *Manager) Snapshots(vm string) (out []Snap, err error) {
	if v := m.vm(vm); v.UEFI {
		return diskSnapshots(v.DiskPath)
	}
	err = m.with(vm, func(d *libvirt.Domain) error {
		all, err := d.ListAllSnapshots(0)
		if err != nil {
			return err
		}
		for i := range all {
			defer all[i].Free()
			x, err := all[i].GetXMLDesc(0)
			if err != nil {
				return err
			}
			var s Snap
			if err := xml.Unmarshal([]byte(x), &s); err != nil {
				return err
			}
			out = append(out, s)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
		return nil
	})
	return
}

func (m *Manager) withSnapshot(vm, snap string, f func(*libvirt.DomainSnapshot) error) error {
	return m.with(vm, func(d *libvirt.Domain) error {
		s, err := d.SnapshotLookupByName(snap, 0)
		if err != nil {
			return err
		}
		defer s.Free()
		return f(s)
	})
}

func (m *Manager) Revert(vm, snap string) error {
	if m.isUEFI(vm) {
		return m.offline(vm, "-a", snap)
	}
	return m.withSnapshot(vm, snap, func(s *libvirt.DomainSnapshot) error { return s.RevertToSnapshot(0) })
}

func (m *Manager) DeleteSnapshot(vm, snap string) error {
	if m.isUEFI(vm) {
		return m.offline(vm, "-d", snap)
	}
	return m.withSnapshot(vm, snap, func(s *libvirt.DomainSnapshot) error { return s.Delete(0) })
}

// VM UEFI: libvirt cũ không chụp được snapshot khi có pflash, nên dùng
// snapshot ổ đĩa của qemu-img khi VM đã tắt.
func (m *Manager) vm(name string) VM {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.VMs[name]
}

func (m *Manager) isUEFI(name string) bool { return m.vm(name).UEFI }

func (m *Manager) offline(name, op, snap string) error {
	v := m.vm(name)
	if v.Format != "qcow2" {
		return fmt.Errorf("snapshot offline yêu cầu ổ qcow2; định dạng hiện tại là %q", v.Format)
	}
	return m.with(name, func(d *libvirt.Domain) error {
		on, err := d.IsActive()
		if err != nil {
			return err
		}
		if on {
			return errors.New("VM UEFI: hãy tắt máy trước khi thao tác snapshot")
		}
		return diskSnapshot(v.DiskPath, op, snap)
	})
}
