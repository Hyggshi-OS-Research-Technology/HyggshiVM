package ui

import (
	"strconv"
	"time"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"hyggshi-vm/internal/core"
)

func newDialog(parent *gtk.ApplicationWindow, title string) (*gtk.Window, *gtk.Box) {
	d := gtk.NewWindow()
	d.SetTitle(title)
	d.SetTransientFor(&parent.Window)
	d.SetModal(true)
	d.SetDefaultSize(420, -1)
	box := gtk.NewBox(gtk.OrientationVertical, 8)
	margins(box)
	d.SetChild(box)
	return d, box
}

func addButton(box *gtk.Box, label string, f func()) {
	b := gtk.NewButtonWithLabel(label)
	b.ConnectClicked(f)
	box.Append(b)
}

func addEntry(box *gtk.Box, hint, value string) *gtk.Entry {
	l := gtk.NewLabel(hint)
	l.SetXAlign(0)
	e := gtk.NewEntry()
	e.SetText(value)
	box.Append(l)
	box.Append(e)
	return e
}

func settingsDialog(win *gtk.ApplicationWindow, m *core.Manager, run runner, v core.Info) {
	d, box := newDialog(win, "Cài đặt "+v.Name)
	ram := addEntry(box, "RAM (MB)", strconv.Itoa(v.MemoryMB))
	cpu := addEntry(box, "Số CPU", strconv.Itoa(v.CPUs))
	desktop := gtk.NewCheckButtonWithLabel("Âm thanh và clipboard (SPICE)")
	desktop.SetActive(v.Desktop)
	box.Append(desktop)
	displays := addEntry(box, "Số màn hình VirtIO (1–4)", strconv.Itoa(max(v.Displays, 1)))
	usb := addEntry(box, "USB passthrough vendor:product, cách nhau bằng dấu phẩy (lsusb)", v.USB)
	forwards := addEntry(box, "Port forwarding, máy thật:máy ảo (vd 2222:22)", v.Forwards)
	addButton(box, "Lưu", func() {
		on, ports, usbIDs := desktop.Active(), forwards.Text(), usb.Text()
		mem, _ := strconv.Atoi(ram.Text())
		n, _ := strconv.Atoi(cpu.Text())
		headCount, _ := strconv.Atoi(displays.Text())
		d.Close()
		run("Lưu cấu hình "+v.Name, func() error { return m.Update(v.Name, mem, n, on, ports, headCount, usbIDs) })
	})
	d.Present()
}

func snapshotDialog(win *gtk.ApplicationWindow, m *core.Manager, run runner, vm string) {
	d, box := newDialog(win, "Snapshot của "+vm)
	name := addEntry(box, "Tên (bỏ trống để đặt tự động)", "")
	desc := addEntry(box, "Mô tả (VM UEFI không lưu mô tả, phải tắt máy khi chụp)", "")
	// đóng hộp thoại trước khi chạy, mở lại sẽ thấy danh sách mới
	act := func(label string, op func() error) {
		d.Close()
		run(label, op)
	}
	addButton(box, "Chụp snapshot", func() {
		n, ds := name.Text(), desc.Text()
		act("Chụp snapshot", func() error { return m.CreateSnapshot(vm, n, ds) })
	})
	snaps, err := m.Snapshots(vm)
	if err != nil {
		box.Append(gtk.NewLabel(err.Error()))
	}
	for _, s := range snaps {
		s := s
		l := gtk.NewLabel(s.Name + " (" + time.Unix(s.Created, 0).Format("02/01/2006 15:04") + ")\n" + s.Desc)
		l.SetXAlign(0)
		l.SetHExpand(true)
		row := gtk.NewBox(gtk.OrientationHorizontal, 6)
		row.Append(l)
		addButton(row, "Khôi phục", func() {
			act("Khôi phục "+s.Name, func() error { return m.Revert(vm, s.Name) })
		})
		addButton(row, "Xoá", func() {
			act("Xoá snapshot "+s.Name, func() error { return m.DeleteSnapshot(vm, s.Name) })
		})
		box.Append(row)
	}
	d.Present()
}

func deleteDialog(win *gtk.ApplicationWindow, m *core.Manager, run runner, v core.Info) {
	d, box := newDialog(win, "Xoá "+v.Name)
	disk := gtk.NewCheckButtonWithLabel("Xoá cả file ổ đĩa (không khôi phục được)")
	disk.SetSensitive(!v.Existing)
	path := gtk.NewLabel(v.DiskPath)
	path.SetWrap(true)
	box.Append(path)
	box.Append(disk)
	addButton(box, "Xoá VM", func() {
		remove := disk.Active()
		d.Close()
		run("Xoá "+v.Name, func() error { return m.Delete(v.Name, remove) })
	})
	d.Present()
}

func copyDialog(win *gtk.ApplicationWindow, m *core.Manager, run runner, vm string) {
	d, box := newDialog(win, "Nhân bản / đổi tên "+vm)
	name := addEntry(box, "Tên mới (VM phải đang tắt)", vm+"-copy")
	act := func(label string, op func(string, string) error) {
		n := name.Text()
		d.Close()
		run(label+" "+vm, func() error { return op(vm, n) })
	}
	addButton(box, "Nhân bản", func() { act("Nhân bản", m.Clone) })
	addButton(box, "Đổi tên", func() { act("Đổi tên", m.Rename) })
	d.Present()
}
