package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
	coreglib "github.com/diamondburned/gotk4/pkg/core/glib"
	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"hyggshi-vm/internal/core"
)

func Run(m *core.Manager) int {
	app := gtk.NewApplication("dev.hyggshi.vm", gio.ApplicationFlagsNone)
	app.ConnectActivate(func() { build(app, m) })
	return app.Run(os.Args)
}

type runner func(string, func() error)

func margins(w *gtk.Box) {
	w.SetMarginTop(12)
	w.SetMarginBottom(12)
	w.SetMarginStart(12)
	w.SetMarginEnd(12)
}

func build(app *gtk.Application, m *core.Manager) {
	win := gtk.NewApplicationWindow(app)
	win.SetTitle("Hyggshi VM")
	win.SetDefaultSize(960, 600)

	list := gtk.NewListBox()
	preview := gtk.NewPicture()
	preview.SetSizeRequest(400, 300)
	preview.SetVExpand(true)
	info := gtk.NewLabel("Chưa chọn máy ảo. Kéo file ISO hoặc ổ đĩa vào đây để tạo VM.")
	info.SetXAlign(0)
	info.SetWrap(true)
	info.SetSelectable(true)
	status := gtk.NewLabel("")
	status.SetXAlign(0)
	status.SetWrap(true)

	var vms []core.Info
	var selected, last string
	var shooting bool
	shot := filepath.Join(os.TempDir(), fmt.Sprintf("hyggshi-%d.png", os.Getpid()))

	show := func() {
		for _, v := range vms {
			if v.Name != selected {
				continue
			}
			iso := v.ISO
			if iso == "" {
				iso = "không có"
			}
			fw := "BIOS"
			if v.UEFI {
				fw = "UEFI"
			}
			info.SetText(fmt.Sprintf("%s\nCPU: %d\nRAM: %d MB\nỔ đĩa: %d GB, %s\nISO: %s\nFirmware: %s", v.Name, v.CPUs, v.MemoryMB, v.DiskGB, v.DiskPath, iso, fw))
			if !v.Running {
				preview.SetPaintable(nil)
				return
			}
			if shooting {
				return
			}
			shooting = true
			name := v.Name
			go func() {
				err := m.Screenshot(name, shot)
				glib.IdleAdd(func() {
					shooting = false
					if err != nil {
						status.SetText("Xem trước lỗi: " + err.Error())
					} else if name == selected {
						preview.SetFilename(shot)
					}
				})
			}()
			return
		}
		preview.SetPaintable(nil)
	}
	refresh := func() {
		cur := m.List()
		if s := fmt.Sprint(cur); s != last {
			last, vms = s, cur
			keep := selected
			for r := list.RowAtIndex(0); r != nil; r = list.RowAtIndex(0) {
				list.Remove(r)
			}
			for i, v := range vms {
				state := "Đã tắt"
				if v.Running {
					state = "Đang chạy"
				}
				l := gtk.NewLabel(v.Name + "\n" + state)
				l.SetXAlign(0)
				list.Append(l)
				if v.Name == keep {
					list.SelectRow(list.RowAtIndex(i))
				}
			}
		}
		show()
	}
	list.ConnectRowSelected(func(r *gtk.ListBoxRow) {
		if r != nil && r.Index() < len(vms) && selected != vms[r.Index()].Name {
			selected = vms[r.Index()].Name
			preview.SetPaintable(nil)
			show()
		}
	})

	run := runner(func(label string, op func() error) {
		status.SetText(label + "…")
		go func() {
			err := op()
			glib.IdleAdd(func() {
				if err != nil {
					status.SetText(label + " thất bại: " + err.Error())
				} else {
					status.SetText(label + ": xong")
				}
				refresh()
			})
		}()
	})

	bar := gtk.NewHeaderBar()
	add := gtk.NewButtonWithLabel("Tạo VM")
	add.ConnectClicked(func() { createDialog(win, m, run, "") })
	bar.PackStart(add)
	imp := gtk.NewButtonWithLabel("Nhập")
	imp.SetTooltipText("Thêm các VM có sẵn trong libvirt")
	imp.ConnectClicked(func() { run("Nhập VM từ libvirt", m.Import) })
	bar.PackStart(imp)
	backupImport := gtk.NewButtonWithLabel("Nhập backup")
	backupImport.ConnectClicked(func() { importBackupDialog(win, m, run) })
	bar.PackStart(backupImport)
	button := func(label, icon string, op func(string) error) {
		b := gtk.NewButtonFromIconName(icon)
		b.SetTooltipText(label)
		b.ConnectClicked(func() {
			if name := selected; name != "" {
				run(label+" "+name, func() error { return op(name) })
			}
		})
		bar.PackStart(b)
	}
	button("Khởi động", "media-playback-start-symbolic", m.Start)
	button("Mở màn hình", "video-display-symbolic", func(n string) error {
		c := exec.Command("virt-viewer", "-c", m.URI(), n)
		if err := c.Start(); err != nil {
			return err
		}
		go c.Wait()
		return nil
	})
	button("Tắt", "system-shutdown-symbolic", m.Shutdown)
	button("Buộc tắt", "process-stop-symbolic", m.ForceOff)
	dialog := func(tip, icon string, open func(core.Info)) {
		b := gtk.NewButtonFromIconName(icon)
		b.SetTooltipText(tip)
		b.ConnectClicked(func() {
			for _, v := range vms {
				if v.Name == selected {
					open(v)
					return
				}
			}
		})
		bar.PackStart(b)
	}
	dialog("Nhân bản / đổi tên", "edit-copy-symbolic", func(v core.Info) { copyDialog(win, m, run, v.Name) })
	dialog("Cài đặt", "emblem-system-symbolic", func(v core.Info) { settingsDialog(win, m, run, v) })
	dialog("Snapshot", "camera-photo-symbolic", func(v core.Info) { snapshotDialog(win, m, run, v.Name) })
	dialog("Export backup", "document-save-symbolic", func(v core.Info) {
		chooser := gtk.NewFileChooserNative("Export backup của "+v.Name, &win.Window, gtk.FileChooserActionSave, "Lưu", "Huỷ")
		chooser.SetCurrentName(v.Name + ".hvmbackup")
		chooser.ConnectResponse(func(id int) {
			if id == int(gtk.ResponseAccept) && chooser.File() != nil {
				path, name := chooser.File().Path(), v.Name
				run("Export backup "+name, func() error { return m.Export(name, path) })
			}
		})
		chooser.Show()
	})
	dialog("Xoá VM", "user-trash-symbolic", func(v core.Info) { deleteDialog(win, m, run, v) })
	win.SetTitlebar(bar)

	side := gtk.NewScrolledWindow()
	side.SetChild(list)
	side.SetSizeRequest(220, -1)
	detail := gtk.NewBox(gtk.OrientationVertical, 8)
	margins(detail)
	detail.Append(preview)
	detail.Append(info)
	detail.Append(status)
	paned := gtk.NewPaned(gtk.OrientationHorizontal)
	paned.SetStartChild(side)
	paned.SetEndChild(detail)
	win.SetChild(paned)

	drop := gtk.NewDropTarget(gio.GTypeFile, gdk.ActionCopy)
	drop.ConnectDrop(func(v *coreglib.Value, x, y float64) bool {
		f, ok := v.GoValue().(interface{ Path() string })
		if !ok || f.Path() == "" {
			return false
		}
		createDialog(win, m, run, f.Path())
		return true
	})
	win.AddController(drop)

	refresh()
	glib.TimeoutSecondsAdd(2, func() bool { refresh(); return true })
	win.Present()
}

func importBackupDialog(parent *gtk.ApplicationWindow, m *core.Manager, run runner) {
	d := gtk.NewWindow()
	d.SetTitle("Nhập backup VM")
	d.SetTransientFor(&parent.Window)
	d.SetModal(true)
	box := gtk.NewBox(gtk.OrientationVertical, 6)
	margins(box)
	nameLabel := gtk.NewLabel("Tên VM mới")
	nameLabel.SetXAlign(0)
	name := gtk.NewEntry()
	name.SetText("vm-import")
	pathLabel := gtk.NewLabel("Chưa chọn file backup")
	pathLabel.SetXAlign(0)
	pathLabel.SetWrap(true)
	var path string
	choose := gtk.NewButtonWithLabel("Chọn file backup…")
	choose.ConnectClicked(func() {
		chooser := gtk.NewFileChooserNative("Chọn gói backup Hyggshi", d, gtk.FileChooserActionOpen, "Chọn", "Huỷ")
		chooser.ConnectResponse(func(id int) {
			if id == int(gtk.ResponseAccept) && chooser.File() != nil {
				path = chooser.File().Path()
				pathLabel.SetText(path)
			}
		})
		chooser.Show()
	})
	importButton := gtk.NewButtonWithLabel("Nhập VM")
	importButton.ConnectClicked(func() {
		backup, vmName := path, name.Text()
		d.Close()
		run("Nhập backup "+vmName, func() error { return m.ImportBackup(backup, vmName) })
	})
	box.Append(nameLabel)
	box.Append(name)
	box.Append(pathLabel)
	box.Append(choose)
	box.Append(importButton)
	d.SetChild(box)
	d.Present()
}

func createDialog(parent *gtk.ApplicationWindow, m *core.Manager, run runner, dropped string) {
	d := gtk.NewWindow()
	d.SetTitle("Tạo máy ảo")
	d.SetTransientFor(&parent.Window)
	d.SetModal(true)
	d.SetDefaultSize(460, -1)
	box := gtk.NewBox(gtk.OrientationVertical, 6)
	margins(box)
	label := func(text string) {
		l := gtk.NewLabel(text)
		l.SetXAlign(0)
		box.Append(l)
	}
	field := func(text, value string) *gtk.Entry {
		label(text)
		e := gtk.NewEntry()
		e.SetText(value)
		box.Append(e)
		return e
	}
	var chooser *gtk.FileChooserNative
	picker := func(text string, action func() gtk.FileChooserAction) *gtk.Entry {
		label(text)
		row := gtk.NewBox(gtk.OrientationHorizontal, 6)
		e := gtk.NewEntry()
		e.SetHExpand(true)
		b := gtk.NewButtonWithLabel("Chọn…")
		b.ConnectClicked(func() {
			chooser = gtk.NewFileChooserNative(text, d, action(), "Chọn", "Huỷ")
			chooser.ConnectResponse(func(id int) {
				if id == int(gtk.ResponseAccept) {
					e.SetText(chooser.File().Path())
				}
			})
			chooser.Show()
		})
		row.Append(e)
		row.Append(b)
		box.Append(row)
		return e
	}
	name := field("Tên", "")
	ram := field("RAM (MB)", "2048")
	cpu := field("Số CPU", "2")
	label("Firmware (không đổi được sau khi tạo)")
	firmware := gtk.NewDropDownFromStrings([]string{"BIOS", "UEFI"})
	box.Append(firmware)
	iso := picker("File ISO cài đặt", func() gtk.FileChooserAction { return gtk.FileChooserActionOpen })
	use := gtk.NewCheckButtonWithLabel("Dùng ổ đĩa có sẵn")
	box.Append(use)
	path := picker("File ổ đĩa (bỏ trống để tạo ở thư mục mặc định)", func() gtk.FileChooserAction {
		if use.Active() {
			return gtk.FileChooserActionOpen
		}
		return gtk.FileChooserActionSave
	})
	size := field("Dung lượng ổ đĩa mới (GB)", "20")
	use.ConnectToggled(func() { size.SetSensitive(!use.Active()) })

	switch strings.ToLower(filepath.Ext(dropped)) {
	case ".iso":
		iso.SetText(dropped)
	case ".qcow2", ".img", ".raw", ".vmdk", ".vdi":
		use.SetActive(true)
		path.SetText(dropped)
	}

	desktop := gtk.NewCheckButtonWithLabel("Âm thanh và clipboard (SPICE)")
	desktop.SetActive(true)
	box.Append(desktop)
	forwards := field("Port forwarding, máy thật:máy ảo (vd 2222:22)", "")
	ok := gtk.NewButtonWithLabel("Tạo")
	ok.ConnectClicked(func() {
		text := func(e *gtk.Entry) string { return strings.TrimSpace(e.Text()) }
		num := func(e *gtk.Entry) int { n, _ := strconv.Atoi(text(e)); return n }
		v := core.VM{Name: text(name), MemoryMB: num(ram), CPUs: num(cpu), DiskGB: num(size), ISO: text(iso), DiskPath: text(path), Existing: use.Active(), UEFI: firmware.Selected() == 1, Desktop: desktop.Active(), Forwards: text(forwards)}
		d.Close()
		run("Tạo "+v.Name, func() error { return m.Create(v) })
	})
	box.Append(ok)
	d.SetChild(box)
	d.Present()
}
