package main

import (
	"encoding/binary"
	"hash/crc32"
	"runtime"
)

// ---------------------------------------------------------------------------
// Theme
// ---------------------------------------------------------------------------

type iconTheme int

const (
	themeDark  iconTheme = iota // dark taskbar → bright icon
	themeLight                  // light taskbar → dark icon
)

// iconFor returns the tray icon bytes for the given state and theme.
// On a dark taskbar, icons are bright/colored; on a light taskbar,
// icons are darker/muted so they remain visible.
func iconForTheme(state trayState, theme iconTheme) []byte {
	pngBytes := makeCirclePNG(iconColor(state, theme))

	if runtime.GOOS == "windows" {
		return wrapICO(pngBytes)
	}
	return pngBytes
}

func iconColor(state trayState, theme iconTheme) [3]byte {
	if theme == themeLight {
		return iconColorLight(state)
	}
	return iconColorDark(state)
}

func iconColorDark(state trayState) [3]byte {
	switch state {
	case stateRunning:
		return [3]byte{0x22, 0xC5, 0x5E} // green
	case stateDegraded:
		return [3]byte{0xF5, 0x9E, 0x0B} // orange
	case stateDisconnected:
		return [3]byte{0xEF, 0x44, 0x44} // red
	default:
		return [3]byte{0x38, 0x6C, 0xF6} // blue (starting)
	}
}

func iconColorLight(state trayState) [3]byte {
	switch state {
	case stateRunning:
		return [3]byte{0x16, 0xA3, 0x4A} // darker green
	case stateDegraded:
		return [3]byte{0xD9, 0x77, 0x06} // darker orange
	case stateDisconnected:
		return [3]byte{0xDC, 0x26, 0x26} // darker red
	default:
		return [3]byte{0x25, 0x63, 0xEB} // darker blue
	}
}

// ---------------------------------------------------------------------------
// PNG generation (no image package — zero external dependencies)
// ---------------------------------------------------------------------------

const iconSize = 32

func makeCirclePNG(col [3]byte) []byte {
	radius := float64(iconSize) / 2
	center := radius - 0.5

	pixels := make([]byte, iconSize*iconSize*4)
	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize; x++ {
			dx := float64(x) - center
			dy := float64(y) - center
			dist := dx*dx + dy*dy

			idx := (y*iconSize + x) * 4
			pixels[idx] = col[0]
			pixels[idx+1] = col[1]
			pixels[idx+2] = col[2]

			rSq := radius * radius
			if dist <= rSq {
				pixels[idx+3] = 255
			} else {
				edgeDist := dist - rSq
				if edgeDist <= 4 {
					pixels[idx+3] = byte(255 - int(edgeDist*63.75))
				} else {
					pixels[idx+3] = 0
				}
			}
		}
	}

	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], iconSize)
	binary.BigEndian.PutUint32(ihdr[4:8], iconSize)
	ihdr[8] = 8  // bit depth
	ihdr[9] = 6  // color type: RGBA
	ihdr[10] = 0 // compression
	ihdr[11] = 0 // filter
	ihdr[12] = 0 // interlace

	raw := make([]byte, 0, iconSize*(1+iconSize*4))
	for y := 0; y < iconSize; y++ {
		raw = append(raw, 0)
		rowStart := y * iconSize * 4
		raw = append(raw, pixels[rowStart:rowStart+iconSize*4]...)
	}
	compressed := deflate(raw)

	var out []byte
	out = append(out, pngSignature...)
	out = appendChunk(out, "IHDR", ihdr)
	out = appendChunk(out, "IDAT", compressed)
	out = appendChunk(out, "IEND", nil)
	return out
}

var pngSignature = []byte{137, 80, 78, 71, 13, 10, 26, 10}

func appendChunk(buf []byte, chunkType string, data []byte) []byte {
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(data)))
	buf = append(buf, length...)
	buf = append(buf, chunkType...)
	buf = append(buf, data...)
	check := crc32.NewIEEE()
	check.Write([]byte(chunkType))
	check.Write(data)
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, check.Sum32())
	buf = append(buf, crc...)
	return buf
}

// deflate produces a zlib-compressed blob using stored (uncompressed) blocks.
func deflate(data []byte) []byte {
	out := []byte{0x78, 0x01} // zlib header

	off := 0
	for off < len(data) {
		remaining := len(data) - off
		chunk := remaining
		if chunk > 65535 {
			chunk = 65535
		}

		isLast := off+chunk >= len(data)
		var header byte
		if isLast {
			header = 0x01 // BFINAL=1, BTYPE=00 (stored)
		} else {
			header = 0x00
		}
		out = append(out, header)

		LEN := make([]byte, 2)
		NLEN := make([]byte, 2)
		binary.LittleEndian.PutUint16(LEN, uint16(chunk))
		binary.LittleEndian.PutUint16(NLEN, uint16(^chunk))
		out = append(out, LEN...)
		out = append(out, NLEN...)
		out = append(out, data[off:off+chunk]...)
		off += chunk
	}

	s1 := uint32(1)
	s2 := uint32(0)
	for _, b := range data {
		s1 = (s1 + uint32(b)) % 65521
		s2 = (s2 + s1) % 65521
	}
	adler := s2<<16 | s1
	adlerBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(adlerBytes, adler)
	out = append(out, adlerBytes...)

	return out
}

// ---------------------------------------------------------------------------
// ICO wrapper (Windows only)
// ---------------------------------------------------------------------------

func wrapICO(png []byte) []byte {
	out := make([]byte, 0, 6+16+len(png))

	out = append(out, 0, 0)       // reserved
	out = append(out, 1, 0)       // type: ICO
	out = append(out, 1, 0)       // count: 1

	out = append(out, iconSize)   // width
	out = append(out, iconSize)   // height
	out = append(out, 0)          // color palette
	out = append(out, 0)          // reserved
	out = append(out, 1, 0)       // color planes
	out = append(out, 32, 0)      // bits per pixel

	pngSize := make([]byte, 4)
	binary.LittleEndian.PutUint32(pngSize, uint32(len(png)))
	out = append(out, pngSize...)

	offset := make([]byte, 4)
	binary.LittleEndian.PutUint32(offset, 22)
	out = append(out, offset...)

	out = append(out, png...)
	return out
}
