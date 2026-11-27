package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // register decoders
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const thumbSize = 360 // longest side, in pixels

// thumbSem limits concurrent decodes: a 12-megapixel photo needs ~50 MB
// while decoding, which matters on an old phone.
var thumbSem = make(chan struct{}, 2)

func thumbable(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif":
		return true
	}
	return false
}

// handleThumb serves a small cached JPEG preview of an image. Formats the
// Go standard library can't decode (HEIC, WebP) fall back to the original.
func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	abs, err := s.resolve(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	fi, err := os.Stat(abs)
	if err != nil || fi.IsDir() {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if !thumbable(fi.Name()) || s.opt.ThumbDir == "" || fi.Size() > 80<<20 {
		serveFile(w, r, abs, false)
		return
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", abs, fi.Size(), fi.ModTime().UnixNano())))
	cache := filepath.Join(s.opt.ThumbDir, hex.EncodeToString(sum[:16])+".jpg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if _, err := os.Stat(cache); err == nil {
		w.Header().Set("Content-Type", "image/jpeg")
		http.ServeFile(w, r, cache)
		return
	}

	thumbSem <- struct{}{}
	data, err := makeThumb(abs)
	<-thumbSem
	if err != nil {
		serveFile(w, r, abs, false) // undecodable: let the browser try
		return
	}
	if err := os.MkdirAll(s.opt.ThumbDir, 0o700); err == nil {
		tmp := cache + ".tmp"
		if os.WriteFile(tmp, data, 0o600) == nil {
			_ = os.Rename(tmp, cache)
		}
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(data)
}

func makeThumb(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	orient := 1
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".jpg" || ext == ".jpeg" {
		orient = jpegOrientation(f)
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	dst := orientImage(downscale(src, thumbSize), orient)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 78}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// downscale shrinks img so its longest side is at most max, averaging a
// 3x3 grid of samples per output pixel (cheap but smooth enough).
func downscale(img image.Image, max int) *image.RGBA {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := sw, sh
	if sw > max || sh > max {
		if sw >= sh {
			dw, dh = max, sh*max/sw
		} else {
			dw, dh = sw*max/sh, max
		}
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	const n = 3
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var r, g, bl, a uint32
			for j := 0; j < n; j++ {
				sy := b.Min.Y + ((y*n+j)*sh+sh/2)/(dh*n)
				for i := 0; i < n; i++ {
					sx := b.Min.X + ((x*n+i)*sw+sw/2)/(dw*n)
					cr, cg, cb, ca := img.At(sx, sy).RGBA()
					r, g, bl, a = r+cr, g+cg, bl+cb, a+ca
				}
			}
			const d = n * n * 257
			out.SetRGBA(x, y, color.RGBA{uint8(r / d), uint8(g / d), uint8(bl / d), uint8(a / d)})
		}
	}
	return out
}

// orientImage applies an EXIF orientation (1-8) to img.
func orientImage(img *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	ow, oh := w, h
	if o >= 5 {
		ow, oh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch o {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			out.SetRGBA(nx, ny, img.RGBAAt(x, y))
		}
	}
	return out
}

// jpegOrientation reads the EXIF orientation tag from a JPEG, or 1.
func jpegOrientation(r io.Reader) int {
	head := make([]byte, 128<<10)
	n, _ := io.ReadFull(r, head)
	head = head[:n]
	if len(head) < 4 || head[0] != 0xFF || head[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(head) {
		if head[i] != 0xFF {
			return 1
		}
		marker := head[i+1]
		segLen := int(binary.BigEndian.Uint16(head[i+2:]))
		if marker == 0xDA || segLen < 2 { // start of scan: no more metadata
			return 1
		}
		seg := head[i+4 : min(len(head), i+2+segLen)]
		if marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		i += 2 + segLen
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	off := int(bo.Uint32(t[4:]))
	if off+2 > len(t) {
		return 1
	}
	count := int(bo.Uint16(t[off:]))
	for k := 0; k < count; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			v := int(bo.Uint16(t[e+8:]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}
