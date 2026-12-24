package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckResources(t *testing.T) {
	if checkResources(2048, 1) != nil {
		t.Fatal("cấu hình hợp lệ bị từ chối")
	}
	if checkResources(100, 1) == nil || checkResources(2048, 0) == nil {
		t.Fatal("cấu hình sai được chấp nhận")
	}
}

func TestSnapshotXML(t *testing.T) {
	x, err := snapshotXML("", "a<b", time.Date(2026, 1, 2, 3, 4, 5, 6e6, time.UTC))
	if err != nil || !strings.Contains(x, "20260102-030405-006") || !strings.Contains(x, "a&lt;b") {
		t.Fatal(x, err)
	}
}

func TestDomainXML(t *testing.T) {
	for _, uefi := range []bool{false, true} {
		x, err := domainXML(VM{Name: "t", MemoryMB: 512, CPUs: 1, DiskPath: "/tmp/d", Format: "qcow2", UEFI: uefi}, false)
		if err != nil || strings.Contains(x, "firmware='efi'") != uefi {
			t.Fatal(x, err)
		}
		if _, err := exec.LookPath("virt-xml-validate"); err == nil {
			f := filepath.Join(t.TempDir(), "d.xml")
			os.WriteFile(f, []byte(x), 0o600)
			if out, err := exec.Command("virt-xml-validate", f, "domain").CombinedOutput(); err != nil {
				t.Fatal(string(out))
			}
		}
	}
}

func TestDiskSnapshot(t *testing.T) {
	if _, err := exec.LookPath("qemu-img"); err != nil {
		t.Skip("không có qemu-img")
	}
	p := filepath.Join(t.TempDir(), "d.qcow2")
	if err := createDisk(p, 1); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"-c", "-a"} {
		if err := diskSnapshot(p, op, "s1"); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := diskSnapshots(p); err != nil || len(s) != 1 {
		t.Fatal(s, err)
	}
	if diskSnapshot(p, "-c", "s1") == nil {
		t.Fatal("cho phép trùng tên")
	}
}

func TestParseDomain(t *testing.T) {
	x, err := domainXML(VM{Name: "t", MemoryMB: 512, CPUs: 2, DiskPath: "/d", Format: "qcow2", ISO: "/i", UEFI: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	x = strings.Replace(x, "unit='MiB'>512", "unit='KiB'>524288", 1)
	v, err := parseDomain(x)
	if err != nil || v.MemoryMB != 512 || v.CPUs != 2 || v.DiskPath != "/d" || v.ISO != "/i" || !v.UEFI {
		t.Fatal(v, err)
	}
}

func TestApplyExtras(t *testing.T) {
	base, _ := domainXML(VM{Name: "t", MemoryMB: 512, CPUs: 1, DiskPath: "/d", Format: "qcow2"}, false)
	on, err := applyExtras(base, true, "2222:22", 2, "046d:c534", false)
	if err != nil || !strings.Contains(on, "type='spice'") || !strings.Contains(on, "127.0.0.1:2222-:22") || !strings.Contains(on, "heads='2'") || !strings.Contains(on, "0x046d") || strings.Contains(on, "<interface") {
		t.Fatal(on, err)
	}
	off, err := applyExtras(on, false, "", 1, "", false)
	if err != nil || strings.Contains(off, "spice") || strings.Contains(off, "hostfwd") || !strings.Contains(off, "<interface type='user'>") {
		t.Fatal(off, err)
	}
	if strings.Contains(off, "ua-hyggshi-usb-") || !strings.Contains(off, "heads='1'") {
		t.Fatal(off)
	}
	for _, x := range []string{on, off} {
		if _, err := exec.LookPath("virt-xml-validate"); err == nil {
			f := filepath.Join(t.TempDir(), "d.xml")
			os.WriteFile(f, []byte(x), 0o600)
			if out, err := exec.Command("virt-xml-validate", f, "domain").CombinedOutput(); err != nil {
				t.Fatal(string(out))
			}
		}
	}
	for _, bad := range []string{"22:22", "2222", "2222:22,2222:80", "2222:22,x"} {
		if _, err := parseForwards(bad); err == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{"1234", "zzzz:0001", "1234:0001,1234:0001"} {
		if _, err := usbHostdevXML(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
