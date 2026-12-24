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

## USB và nhiều màn hình
Trong **Cài đặt**, có thể đặt 1–4 màn hình VirtIO và truyền USB qua ID
`vendor:product` lấy từ `lsusb` (ví dụ `046d:c534`). Thiết bị USB cần có quyền
truy cập từ libvirt/QEMU; một số thiết bị sẽ bị ngắt khỏi host khi VM chạy.

## Backup VM
Tắt VM trước khi export. Gói `.hvmbackup` chứa cấu hình và bản ổ đĩa qcow2
độc lập (đã flatten backing chain); ISO không được đóng gói vì thường lớn và
phụ thuộc host. Dùng nút **Export backup** và **Nhập backup** trong ứng dụng.
Khi nhập, đặt tên VM mới; file backup gốc không bị thay đổi.

## AppImage
Workflow `.github/workflows/build.yml` build AppImage khi push, mở PR hoặc chạy tay
(tải ở tab Actions, mục Artifacts). Push tag dạng v0.1.0 sẽ tạo GitHub Release.

    chmod +x Hyggshi-VM-x86_64.AppImage
    ./Hyggshi-VM-x86_64.AppImage

Máy chạy vẫn cần cài libvirt, QEMU/KVM, qemu-img và virt-viewer.

## Clipboard
Cài trong máy ảo Linux rồi khởi động lại: `sudo apt install spice-vdagent`
