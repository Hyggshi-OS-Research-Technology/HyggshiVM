# Hyggshi Virtual Machine

## Cài đặt (Ubuntu/Debian)
    sudo apt install golang-go build-essential pkg-config libgtk-4-dev libgirepository1.0-dev \
      libvirt-dev libvirt-daemon-system qemu-system-x86 qemu-utils virt-viewer ovmf qemu-system-modules-spice
    sudo usermod -aG kvm,libvirt $USER   # rồi đăng nhập lại

## Chạy
    go mod tidy
    go run ./cmd/hyggshi-vm

Lần build đầu của gotk4 có thể mất khá lâu.

Cấu hình và ổ đĩa: ~/.local/share/hyggshi-vm/
Mặc định dùng qemu:///session (không cần root, mạng user-mode).
Muốn dùng qemu:///system, thêm "uri" vào config.json; khi đó thư mục
chứa đĩa và ISO phải cho phép người dùng của QEMU truy cập.

## AppImage
Workflow `.github/workflows/build.yml` build AppImage khi push, mở PR hoặc chạy tay
(tải ở tab Actions, mục Artifacts). Push tag dạng v0.1.0 sẽ tạo GitHub Release.

    chmod +x Hyggshi-VM-x86_64.AppImage
    ./Hyggshi-VM-x86_64.AppImage

Máy chạy vẫn cần cài libvirt, QEMU/KVM, qemu-img và virt-viewer.

## Clipboard
Cài trong máy ảo Linux rồi khởi động lại: `sudo apt install spice-vdagent`
