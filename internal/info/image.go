package info

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func isImage(head []byte) bool {
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return true
	case bytes.HasPrefix(head, []byte("\xff\xd8\xff")):
		return true
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		return true
	case bytes.HasPrefix(head, []byte("BM")):
		return true
	case len(head) > 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return true
	case bytes.HasPrefix(head, []byte("II*\x00")), bytes.HasPrefix(head, []byte("MM\x00*")):
		return true
	}
	return false
}

func imageFields(head []byte) ([]Field, bool) {
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		if len(head) < 24 {
			return nil, false
		}
		return imageSize("PNG", int(binary.BigEndian.Uint32(head[16:20])), int(binary.BigEndian.Uint32(head[20:24]))), true
	case bytes.HasPrefix(head, []byte("\xff\xd8\xff")):
		if width, height, ok := jpegSize(head); ok {
			return imageSize("JPEG", width, height), true
		}
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		if len(head) < 10 {
			return nil, false
		}
		return imageSize("GIF", int(binary.LittleEndian.Uint16(head[6:8])), int(binary.LittleEndian.Uint16(head[8:10]))), true
	case bytes.HasPrefix(head, []byte("BM")):
		if len(head) >= 26 {
			width := int(int32(binary.LittleEndian.Uint32(head[18:22])))
			height := int(int32(binary.LittleEndian.Uint32(head[22:26])))
			if height < 0 {
				height = -height
			}
			return imageSize("BMP", width, height), true
		}
	case len(head) > 30 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		if width, height, ok := webpSize(head); ok {
			return imageSize("WebP", width, height), true
		}
	case bytes.HasPrefix(head, []byte("II*\x00")), bytes.HasPrefix(head, []byte("MM\x00*")):
		if width, height, ok := tiffSize(head); ok {
			return imageSize("TIFF", width, height), true
		}
	}
	return nil, false
}

func imageSize(format string, width, height int) []Field {
	return []Field{
		{Label: "Image", Value: format},
		{Label: "Dimensions", Value: fmt.Sprintf("%d × %d", width, height)},
	}
}

func jpegSize(head []byte) (int, int, bool) {
	for index := 2; index+4 < len(head); {
		if head[index] != 0xff {
			index++
			continue
		}
		marker := head[index+1]
		index += 2
		if marker == 0xd8 || marker == 0xd9 || (marker >= 0xd0 && marker <= 0xd7) || marker == 0x01 {
			continue
		}
		if index+2 > len(head) {
			break
		}
		length := int(binary.BigEndian.Uint16(head[index:]))
		if marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc {
			if index+7 <= len(head) {
				height := int(binary.BigEndian.Uint16(head[index+3:]))
				width := int(binary.BigEndian.Uint16(head[index+5:]))
				return width, height, true
			}
			break
		}
		if length < 2 || index+length > len(head) {
			break
		}
		index += length
	}
	return 0, 0, false
}

func webpSize(head []byte) (int, int, bool) {
	chunk := string(head[12:16])
	switch chunk {
	case "VP8 ":
		if len(head) >= 30 {
			width := int(binary.LittleEndian.Uint16(head[26:28]) & 0x3fff)
			height := int(binary.LittleEndian.Uint16(head[28:30]) & 0x3fff)
			return width, height, true
		}
	case "VP8L":
		if len(head) >= 25 {
			bits := binary.LittleEndian.Uint32(head[21:25])
			width := int(bits&0x3fff) + 1
			height := int(bits>>14&0x3fff) + 1
			return width, height, true
		}
	case "VP8X":
		if len(head) >= 30 {
			width := int(head[24]) | int(head[25])<<8 | int(head[26])<<16
			height := int(head[27]) | int(head[28])<<8 | int(head[29])<<16
			return width + 1, height + 1, true
		}
	}
	return 0, 0, false
}

func tiffSize(head []byte) (int, int, bool) {
	var order binary.ByteOrder = binary.LittleEndian
	if string(head[:2]) == "MM" {
		order = binary.BigEndian
	}
	if len(head) < 8 {
		return 0, 0, false
	}
	offset := int(order.Uint32(head[4:8]))
	if offset+2 > len(head) {
		return 0, 0, false
	}
	count := int(order.Uint16(head[offset:]))
	offset += 2
	width, height := 0, 0
	for entry := 0; entry < count && offset+12 <= len(head); entry++ {
		tag := order.Uint16(head[offset:])
		kind := order.Uint16(head[offset+2:])
		value := 0
		if kind == 3 {
			value = int(order.Uint16(head[offset+8:]))
		} else {
			value = int(order.Uint32(head[offset+8:]))
		}
		switch tag {
		case 256:
			width = value
		case 257:
			height = value
		}
		offset += 12
	}
	return width, height, width > 0 && height > 0
}
