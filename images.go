package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxImageSize  = 20 << 20
	maxPhotoBytes = 40 << 20
	maxUpload     = maxPhotoBytes + 1<<20 // Photos plus the other form fields.
	maxPixels     = 50_000_000
	fullSize      = 1600 // Longest side.
	thumbSize     = 800  // Width; shown at up to 400 CSS pixels.
)

var errImage = userError("Bildet kunne ikke leses. Bruk JPEG, PNG eller WebP.")

// productImages re-encodes an upload, which also strips metadata such as GPS position.
func productImages(raw []byte) (full, thumb []byte, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, nil, errImage
	}
	if cfg.Width > maxPixels/cfg.Height {
		return nil, nil, userError("Bildet har for høy oppløsning. Maks 50 megapiksler.")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, errImage
	}
	large := resize(src, fullSize, max(cfg.Width, cfg.Height))
	if format == "jpeg" {
		large = orient(large, jpegOrientation(raw))
	}
	if full, err = encodeJPEG(large); err != nil {
		return nil, nil, err
	}
	thumb, err = encodeJPEG(resize(large, thumbSize, large.Bounds().Dx()))
	return full, thumb, err
}

// resize scales by target/current, never enlarging, onto a white background.
func resize(src image.Image, target, current int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if current > target {
		w, h = max(1, w*target/current), max(1, h*target/current)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func encodeJPEG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 82})
	return b.Bytes(), err
}

// orient applies an EXIF orientation. Phones store rotated photos this way.
func orient(src *image.RGBA, orientation int) *image.RGBA {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			dst.SetRGBA(x, y, src.RGBAAt(sx, sy))
		}
	}
	return dst
}

// jpegOrientation reads the EXIF orientation tag, or returns 1 (upright).
func jpegOrientation(b []byte) int {
	for i := 2; i+4 <= len(b) && b[i] == 0xff && b[i+1] != 0xda; {
		end := i + 2 + int(binary.BigEndian.Uint16(b[i+2:]))
		if end < i+4 || end > len(b) {
			return 1
		}
		if tiff, ok := bytes.CutPrefix(b[i+4:end], []byte("Exif\x00\x00")); ok && b[i+1] == 0xe1 {
			return tiffOrientation(tiff)
		}
		i = end
	}
	return 1
}

func tiffOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if string(b[:2]) == "II" {
		order = binary.LittleEndian
	}
	start := uint64(order.Uint32(b[4:]))
	if start+2 > uint64(len(b)) {
		return 1
	}
	entries := b[start+2:]
	for range order.Uint16(b[start:]) {
		if len(entries) < 12 {
			return 1
		}
		if order.Uint16(entries) == 0x0112 {
			return int(order.Uint16(entries[8:]))
		}
		entries = entries[12:]
	}
	return 1
}
