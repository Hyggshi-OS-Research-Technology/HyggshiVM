package ui

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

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

func build(app *gtk.Application, m *core.Manager) {
	win := gtk.NewApplicationWindow(app)
	win.SetTitle("Hyggshi VM")
	win.SetDefaultSize(760, 480)

	list := gtk.NewListBox()
	status := gtk.NewLabel("Chọn một máy ảo, hoặc bấm “Tạo VM”.")
	status.SetXAlign(0)
	status.SetWrap(true)

	var vms []core.Info
	var selected, last string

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
				l := gtk.NewLabel(fmt.Sprintf("%s\n%s, %d CPU, %d MB RAM, đĩa %d GB", v.Name, state, v.CPUs, v.MemoryMB, v.DiskGB))
				l.SetXAlign(0)
				list.Append(l)
				if v.Name == keep {
					list.SelectRow(list.RowAtIndex(i))
				}
			}
		}
	}
	list.ConnectRowSelected(func(r *gtk.ListBoxRow) {
		if r != nil && r.Index() < len(vms) {
			selected = vms[r.Index()].Name
		}
	})

	// chạy tác vụ ở goroutine để giao diện không bị đơ
	run := func(label string, op func() error) {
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
	}

	bar := gtk.NewHeaderBar()
	add := gtk.NewButtonWithLabel("Tạo VM")
	add.ConnectClicked(func() { createDialog(win, m, run) })
	bar.PackStart(add)
	win.SetTitlebar(bar)

	actions := gtk.NewBox(gtk.OrientationHorizontal, 6)
	button := func(label string, op func(string) error) {
		b := gtk.NewButtonWithLabel(label)
		b.ConnectClicked(func() {
			if name := selected; name != "" {
				run(label+" "+name, func() error { return op(name) })
			}
		})
		actions.Append(b)
	}
	button("Khởi động", m.Start)
	button("Màn hình", func(n string) error {
		c := exec.Command("virt-viewer", "-c", m.URI(), n)
		if err := c.Start(); err != nil {
			return err
		}
		go c.Wait()
		return nil
	})
	button("Tắt", m.Shutdown)
	button("Buộc tắt", m.ForceOff)
	button("Chụp snapshot", m.Snapshot)
	button("Khôi phục snapshot", m.RevertLatest)
	button("Gỡ VM (giữ đĩa)", m.Delete)

	scroll := gtk.NewScrolledWindow()
	scroll.SetChild(list)
	scroll.SetVExpand(true)

	root := gtk.NewBox(gtk.OrientationVertical, 8)
	root.SetMarginTop(10)
	root.SetMarginBottom(10)
	root.SetMarginStart(10)
	root.SetMarginEnd(10)
	root.Append(scroll)
	root.Append(actions)
	root.Append(status)
	win.SetChild(root)

	refresh()
	glib.TimeoutSecondsAdd(3, func() bool { refresh(); return true })
	win.Present()
}

func createDialog(parent *gtk.ApplicationWindow, m *core.Manager, run func(string, func() error)) {
	d := gtk.NewWindow()
	d.SetTitle("Tạo máy ảo")
	d.SetTransientFor(&parent.Window)
	d.SetModal(true)
	d.SetDefaultSize(360, -1)
	box := gtk.NewBox(gtk.OrientationVertical, 6)
	field := func(label, value string) *gtk.Entry {
		l := gtk.NewLabel(label)
		l.SetXAlign(0)
		e := gtk.NewEntry()
		e.SetText(value)
		box.Append(l)
		box.Append(e)
		return e
	}
	name := field("Tên", "")
	ram := field("RAM (MB)", "2048")
	cpu := field("Số CPU", "2")
	disk := field("Ổ đĩa (GB)", "20")
	iso := field("Đường dẫn file ISO", "")

	ok := gtk.NewButtonWithLabel("Tạo")
	ok.ConnectClicked(func() {
		num := func(e *gtk.Entry) int { n, _ := strconv.Atoi(strings.TrimSpace(e.Text())); return n }
		v := core.VM{Name: strings.TrimSpace(name.Text()), MemoryMB: num(ram), CPUs: num(cpu), DiskGB: num(disk), ISO: strings.TrimSpace(iso.Text())}
		d.Close()
		run("Tạo "+v.Name, func() error { return m.Create(v) })
	})
	box.Append(ok)
	d.SetChild(box)
	d.Present()
}
