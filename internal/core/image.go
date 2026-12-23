package core

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
)

// toPNG đổi ảnh PPM (P6) của QEMU sang PNG; định dạng khác được giữ nguyên.
func toPNG(data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte("P6")) {
		if len(data) == 0 {
			return nil, errors.New("ảnh chụp màn hình rỗng")
		}
		return data, nil
	}
	r := bufio.NewReader(bytes.NewReader(data[2:]))
	var w, h, max int
	if _, err := fmt.Fscan(r, &w, &h, &max); err != nil {
		return nil, err
	}
	if max != 255 || w < 1 || h < 1 || w > 16384 || h > 16384 {
		return nil, fmt.Errorf("PPM không hỗ trợ: %dx%d, %d", w, h, max)
	}
	if _, err := r.ReadByte(); err != nil { // khoảng trắng sau header
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	row := make([]byte, w*3)
	for y := 0; y < h; y++ {
		if _, err := io.ReadFull(r, row); err != nil {
			return nil, err
		}
		for x := 0; x < w; x++ {
			p := img.Pix[y*img.Stride+x*4:]
			p[0], p[1], p[2], p[3] = row[x*3], row[x*3+1], row[x*3+2], 255
		}
	}
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}
