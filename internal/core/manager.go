package core

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"sync"
	"text/template"

	"libvirt.org/go/libvirt"
)

type Manager struct {
	conn    *libvirt.Connect
	mu      sync.Mutex // bảo vệ cfg
	cfg     Config
	dir     string
}

type Info struct {
	VM
	Running bool
}

func NewManager() (*Manager, error) {
	dir, err := dataDir()
	if err != nil {
		return nil, err
	}
	cfg, err := loadConfig(filepath.Join(dir, "config.json"))
	if err != nil {
		return nil, fmt.Errorf("đọc config: %w", err)
	}
	conn, err := libvirt.NewConnect(cfg.URI)
	if err != nil {
		return nil, fmt.Errorf("kết nối libvirt: %w", err)
	}
	return &Manager{conn: conn, cfg: cfg, dir: dir}, nil
}

func (m *Manager) Close() { m.conn.Close() }
func (m *Manager) URI() string { return m.cfg.URI }

// List chỉ trả về các VM do Hyggshi tạo.
func (m *Manager) List() []Info {
	m.mu.Lock()
	vms := make([]VM, 0, len(m.cfg.VMs))
	for _, v := range m.cfg.VMs {
		vms = append(vms, v)
	}
	m.mu.Unlock()
	sort.Slice(vms, func(i, j int) bool { return vms[i].Name < vms[j].Name })

	out := make([]Info, len(vms))
	for i, v := range vms {
		out[i] = Info{VM: v}
		if d, err := m.conn.LookupDomainByName(v.Name); err == nil {
			out[i].Running, _ = d.IsActive()
			d.Free()
		}
	}
	return out
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,47}$`)

var domainTmpl = template.Must(template.New("d").Funcs(template.FuncMap{
	"x": func(s string) string {
		var b bytes.Buffer
		xml.EscapeText(&b, []byte(s))
		return b.String()
	},
}).Parse(`<domain type='kvm'>
  <name>{{x .Name}}</name>
  <memory unit='MiB'>{{.MemoryMB}}</memory>
  <vcpu>{{.CPUs}}</vcpu>
  <os{{if .UEFI}} firmware='efi'{{end}}><type arch='x86_64' machine='q35'>hvm</type>{{if .UEFI}}<firmware><feature enabled='no' name='secure-boot'/></firmware>{{end}}<boot dev='hd'/><boot dev='cdrom'/></os>
  <features><acpi/><apic/></features>
  <cpu mode='host-passthrough'/>
  <devices>
    <disk type='file' device='disk'>
      <driver name='qemu' type='{{x .Format}}'/>
      <source file='{{x .DiskPath}}'/>
      <target dev='vda' bus='virtio'/>
    </disk>
    {{if .ISO}}<disk type='file' device='cdrom'>
      <source file='{{x .ISO}}'/>
      <target dev='sda' bus='sata'/>
      <readonly/>
    </disk>{{end}}
    {{if .System}}<interface type='network'><source network='default'/><model type='virtio'/></interface>
    {{else}}<interface type='user'><model type='virtio'/></interface>{{end}}
    <graphics type='vnc' autoport='yes'/>
    <video><model type='virtio' heads='{{if .Displays}}{{.Displays}}{{else}}1{{end}}'/></video>
    <input type='tablet' bus='usb'/>
  </devices>
</domain>`))

func (m *Manager) Create(v VM) error {
	if !nameRe.MatchString(v.Name) {
		return errors.New("tên chỉ gồm chữ không dấu, số, - và _")
	}
	if v.Displays == 0 {
		v.Displays = 1
	}
	if v.Displays < 1 || v.Displays > 4 {
		return errors.New("số màn hình phải từ 1 đến 4")
	}
	if err := checkResources(v.MemoryMB, v.CPUs); err != nil {
		return err
	}
	if !v.Existing && v.DiskGB < 1 {
		return errors.New("ổ đĩa tối thiểu 1 GB")
	}
	if v.ISO != "" {
		if _, err := os.Stat(v.ISO); err != nil {
			return fmt.Errorf("không mở được ISO: %w", err)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, err := m.conn.LookupDomainByName(v.Name); err == nil {
		d.Free()
		return errors.New("tên VM đã tồn tại")
	}
	created := !v.Existing
	if v.Existing {
		f, gb, err := diskInfo(v.DiskPath)
		if err != nil {
			return err
		}
		v.Format, v.DiskGB = f, gb
	} else {
		v.Format = "qcow2"
		if v.DiskPath == "" {
			v.DiskPath = filepath.Join(m.dir, "disks", v.Name+".qcow2")
		}
	}
	x, err := domainXML(v, m.cfg.URI == "qemu:///system")
	if err != nil {
		return err
	}
	x, err = applyExtras(x, v.Desktop, v.Forwards, v.Displays, v.USB, m.cfg.URI == "qemu:///system")
	if err != nil {
		return err
	}
	if created {
		if err := createDisk(v.DiskPath, v.DiskGB); err != nil {
			return err
		}
	}
	d, err := m.conn.DomainDefineXML(x)
	if err != nil {
		if created {
			os.Remove(v.DiskPath)
		}
		return err
	}
	defer d.Free()
	m.cfg.VMs[v.Name] = v
	if err := m.cfg.save(filepath.Join(m.dir, "config.json")); err != nil {
		delete(m.cfg.VMs, v.Name)
		if uerr := d.UndefineFlags(libvirt.DOMAIN_UNDEFINE_NVRAM); uerr != nil {
			return errors.Join(err, uerr)
		}
		if created {
			os.Remove(v.DiskPath)
		}
		return err
	}
	return nil
}

func (m *Manager) with(name string, f func(*libvirt.Domain) error) error {
	d, err := m.conn.LookupDomainByName(name)
	if err != nil {
		return err
	}
	defer d.Free()
	return f(d)
}

// Network Manager: chế độ system cần mạng "default" đang bật.
func (m *Manager) ensureNetwork() error {
	if m.cfg.URI != "qemu:///system" {
		return nil
	}
	n, err := m.conn.LookupNetworkByName("default")
	if err != nil {
		return err
	}
	defer n.Free()
	if on, err := n.IsActive(); err != nil || on {
		return err
	}
	return n.Create()
}

func (m *Manager) Start(name string) error {
	if err := m.ensureNetwork(); err != nil {
		return err
	}
	return m.with(name, (*libvirt.Domain).Create)
}

func (m *Manager) Shutdown(name string) error { return m.with(name, (*libvirt.Domain).Shutdown) }
func (m *Manager) ForceOff(name string) error { return m.with(name, (*libvirt.Domain).Destroy) }

// Delete gỡ VM; chỉ xoá ổ đĩa do app tạo và khi được yêu cầu.
func (m *Manager) Delete(name string, removeDisk bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.cfg.VMs[name]
	err := m.with(name, func(d *libvirt.Domain) error {
		if on, err := d.IsActive(); err != nil || on {
			return errors.Join(errors.New("hãy tắt VM trước khi xoá"), err)
		}
		return d.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA | libvirt.DOMAIN_UNDEFINE_NVRAM)
	})
	if err != nil {
		return err
	}
	delete(m.cfg.VMs, name)
	if err := m.cfg.save(filepath.Join(m.dir, "config.json")); err != nil {
		return err
	}
	if removeDisk && !v.Existing {
		return os.Remove(v.DiskPath)
	}
	return nil
}

func checkResources(memMB, cpus int) error {
	if memMB < 256 || memMB > 1<<20 {
		return errors.New("RAM phải từ 256 MB đến 1 TB")
	}
	if cpus < 1 || cpus > runtime.NumCPU() {
		return fmt.Errorf("số CPU phải từ 1 đến %d", runtime.NumCPU())
	}
	return nil
}

// Update đổi RAM và CPU của VM đang tắt.
func (m *Manager) Update(name string, memMB, cpus int, desktop bool, forwards string, displays int, usb string) error {
	if err := checkResources(memMB, cpus); err != nil {
		return err
	}
	if displays < 1 || displays > 4 {
		return errors.New("số màn hình phải từ 1 đến 4")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.cfg.VMs[name]
	if !ok {
		return errors.New("không tìm thấy VM")
	}
	err := m.with(name, func(d *libvirt.Domain) error {
		if on, err := d.IsActive(); err != nil || on {
			return errors.Join(errors.New("hãy tắt VM trước khi sửa"), err)
		}
		old, err := d.GetXMLDesc(libvirt.DOMAIN_XML_INACTIVE | libvirt.DOMAIN_XML_SECURE)
		if err != nil {
			return err
		}
		x, err := applyExtras(old, desktop, forwards, displays, usb, m.cfg.URI == "qemu:///system")
		if err != nil {
			return err
		}
		nd, err := m.conn.DomainDefineXML(x)
		if err != nil {
			return err
		}
		nd.Free()
		kib := uint64(memMB) * 1024
		for _, f := range []libvirt.DomainMemoryModFlags{libvirt.DOMAIN_MEM_CONFIG | libvirt.DOMAIN_MEM_MAXIMUM, libvirt.DOMAIN_MEM_CONFIG} {
			if err := d.SetMemoryFlags(kib, f); err != nil {
				return err
			}
		}
		for _, f := range []libvirt.DomainVcpuFlags{libvirt.DOMAIN_VCPU_CONFIG | libvirt.DOMAIN_VCPU_MAXIMUM, libvirt.DOMAIN_VCPU_CONFIG} {
			if err := d.SetVcpusFlags(uint(cpus), f); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	v.MemoryMB, v.CPUs, v.Desktop, v.Forwards, v.Displays, v.USB = memMB, cpus, desktop, forwards, displays, usb
	m.cfg.VMs[name] = v
	return m.cfg.save(filepath.Join(m.dir, "config.json"))
}

// Screenshot lưu ảnh màn hình VM đang chạy vào file path.
func (m *Manager) Screenshot(name, path string) error {
	return m.with(name, func(d *libvirt.Domain) error {
		st, err := m.conn.NewStream(0)
		if err != nil {
			return err
		}
		defer st.Free()
		if _, err := d.Screenshot(st, 0, 0); err != nil {
			return err
		}
		var img []byte
		buf := make([]byte, 64*1024)
		for {
			n, err := st.Recv(buf)
			if errors.Is(err, io.EOF) { // đã nhận hết ảnh
				break
			}
			if err != nil {
				st.Abort()
				return err
			}
			if n == 0 {
				break
			}
			img = append(img, buf[:n]...)
		}
		if err := st.Finish(); err != nil {
			return err
		}
		img, err = toPNG(img)
		if err != nil {
			return err
		}
		return os.WriteFile(path, img, 0o600)
	})
}

func domainXML(v VM, system bool) (string, error) {
	var b bytes.Buffer
	err := domainTmpl.Execute(&b, struct {
		VM
		System bool
	}{v, system})
	return b.String(), err
}
