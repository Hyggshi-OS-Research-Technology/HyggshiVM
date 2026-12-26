package core

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	graphicsRe = regexp.MustCompile(`(?s)<graphics\b[^>]*/>|<graphics\b.*?</graphics>`)
	soundRe    = regexp.MustCompile(`(?s)<sound\b[^>]*/>|<sound\b.*?</sound>|<audio\b[^>]*/>|<audio\b.*?</audio>`)
	spiceChRe  = regexp.MustCompile(`(?s)<channel type='spicevmc'>.*?</channel>`)
	qemuCmdRe  = regexp.MustCompile(`(?s)<qemu:commandline>.*?</qemu:commandline>`)
	userNetRe  = regexp.MustCompile(`(?s)<interface type='user'>.*?</interface>`)
	usbHostRe  = regexp.MustCompile(`(?s)<hostdev\b[^>]*>.*?</hostdev>`)
	videoRe       = regexp.MustCompile(`(?s)<video>.*?</video>`)
	virtioModelRe = regexp.MustCompile(`<model\s[^>]*type=('virtio'|"virtio")[^>]*>`)
	headsAttrRe   = regexp.MustCompile(`\s+heads=('[0-9]+'|"[0-9]+")`)
)

// parseForwards đọc "2222:22, 8080:80" (cổng máy thật:cổng máy ảo).
func parseForwards(s string) (string, error) {
	var out string
	seen := map[int]bool{}
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		h, g, ok := strings.Cut(part, ":")
		hp, err1 := strconv.Atoi(h)
		gp, err2 := strconv.Atoi(g)
		if !ok || err1 != nil || err2 != nil || hp < 1024 || hp > 65535 || gp < 1 || gp > 65535 || seen[hp] {
			return "", fmt.Errorf("cổng không hợp lệ %q (dạng 2222:22, cổng máy thật từ 1024, không trùng)", part)
		}
		seen[hp] = true
		out += fmt.Sprintf(",hostfwd=tcp:127.0.0.1:%d-:%d", hp, gp)
	}
	return out, nil
}

// applyExtras sửa XML tại chỗ để giữ nguyên phần cứng khác của VM.
func applyExtras(x string, desktop bool, forwards string, displays int, usb string, system bool) (string, error) {
	rules, err := parseForwards(forwards)
	if err != nil {
		return "", err
	}
	if displays < 1 || displays > 4 {
		return "", errors.New("số màn hình phải từ 1 đến 4")
	}
	usbXML, err := usbHostdevXML(usb)
	if err != nil {
		return "", err
	}
	x = usbHostRe.ReplaceAllStringFunc(x, func(block string) string {
		if strings.Contains(block, "ua-hyggshi-usb-") {
			return ""
		}
		return block
	})
	// chỉ sửa model nằm trong <video>: card mạng cũng có model virtio
	found := false
	x = videoRe.ReplaceAllStringFunc(x, func(video string) string {
		if found || !virtioModelRe.MatchString(video) {
			return video
		}
		found = true
		return virtioModelRe.ReplaceAllStringFunc(video, func(model string) string {
			model = headsAttrRe.ReplaceAllString(model, "")
			end := ">"
			if strings.HasSuffix(model, "/>") {
				end = "/>"
			}
			return strings.TrimSuffix(model, end) + fmt.Sprintf(" heads='%d'", displays) + end
		})
	})
	if !found && displays > 1 {
		return "", errors.New("nhiều màn hình cần video VirtIO")
	}
	var add string
	if desktop != strings.Contains(x, "<graphics type='spice'") {
		x = graphicsRe.ReplaceAllString(x, "")
		x = soundRe.ReplaceAllString(x, "")
		x = spiceChRe.ReplaceAllString(x, "")
		if desktop {
			add = "<graphics type='spice' autoport='yes'/><audio id='1' type='spice'/><sound model='ich9'/>" +
				"<channel type='spicevmc'><target type='virtio' name='com.redhat.spice.0'/></channel>"
		} else {
			add = "<graphics type='vnc' autoport='yes'/>"
		}
	}
	had := strings.Contains(x, "netdev=hg0")
	if had {
		x = qemuCmdRe.ReplaceAllString(x, "")
	}
	var cmd string
	if rules != "" {
		if system || (!had && !userNetRe.MatchString(x)) {
			return "", errors.New("port forwarding chỉ dùng được với mạng user-mode (qemu:///session)")
		}
		if strings.Contains(x, "<qemu:commandline>") {
			return "", errors.New("VM đã có qemu:commandline riêng")
		}
		x = userNetRe.ReplaceAllString(x, "")
		cmd = "<qemu:commandline>"
		for _, a := range []string{"-netdev", "user,id=hg0" + rules, "-device", "virtio-net-pci,netdev=hg0,bus=pcie.0,addr=0x10"} {
			cmd += "<qemu:arg value='" + a + "'/>"
		}
		cmd += "</qemu:commandline>"
		if !strings.Contains(x, "xmlns:qemu=") {
			x = strings.Replace(x, "<domain ", "<domain xmlns:qemu='http://libvirt.org/schemas/domain/qemu/1.0' ", 1)
		}
	} else if had {
		add += "<interface type='user'><model type='virtio'/></interface>"
	}
	x = strings.Replace(x, "</devices>", usbXML+add+"</devices>", 1)
	return strings.Replace(x, "</domain>", cmd+"</domain>", 1), nil
}

func usbHostdevXML(s string) (string, error) {
	var out string
	seen := map[string]bool{}
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		vendor, product, ok := strings.Cut(item, ":")
		if !ok || len(vendor) != 4 || len(product) != 4 || seen[item] {
			return "", fmt.Errorf("USB không hợp lệ %q (dạng vendor:product, ví dụ 046d:c534)", item)
		}
		if _, err := strconv.ParseUint(vendor, 16, 16); err != nil {
			return "", fmt.Errorf("vendor ID USB không hợp lệ: %q", vendor)
		}
		if _, err := strconv.ParseUint(product, 16, 16); err != nil {
			return "", fmt.Errorf("product ID USB không hợp lệ: %q", product)
		}
		seen[item] = true
		out += fmt.Sprintf("<hostdev mode='subsystem' type='usb' managed='yes'><source><vendor id='0x%s'/><product id='0x%s'/></source><alias name='ua-hyggshi-usb-%s-%s'/></hostdev>", vendor, product, vendor, product)
	}
	return out, nil
}
