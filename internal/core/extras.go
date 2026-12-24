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
func applyExtras(x string, desktop bool, forwards string, system bool) (string, error) {
	rules, err := parseForwards(forwards)
	if err != nil {
		return "", err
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
	x = strings.Replace(x, "</devices>", add+"</devices>", 1)
	return strings.Replace(x, "</domain>", cmd+"</domain>", 1), nil
}
