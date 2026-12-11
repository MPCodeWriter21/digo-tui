package info

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

func isVideo(head []byte) bool {
	switch {
	case len(head) > 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "AVI ":
		return true
	case len(head) > 12 && string(head[4:8]) == "ftyp":
		return true
	case len(head) > 4 && bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return true
	}
	return false
}

func videoFields(file *os.File, head []byte) []Field {
	switch {
	case len(head) > 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "AVI ":
		return aviFields(head)
	case len(head) > 12 && string(head[4:8]) == "ftyp":
		return mp4Fields(file, head)
	case bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return matroskaFields(head)
	}
	return nil
}

func aviFields(head []byte) []Field {
	fields := []Field{{Label: "Container", Value: "AVI"}}
	offset := 12
	for offset+8 <= len(head) {
		id := string(head[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(head[offset+4:]))
		body := offset + 8
		if size < 0 || body+size > len(head) {
			break
		}
		switch id {
		case "avih":
			if size >= 40 {
				microseconds := binary.LittleEndian.Uint32(head[body:])
				frames := binary.LittleEndian.Uint32(head[body+16:])
				width := binary.LittleEndian.Uint32(head[body+32:])
				height := binary.LittleEndian.Uint32(head[body+36:])
				if width > 0 && height > 0 {
					fields = append(fields, Field{Label: "Dimensions", Value: fmt.Sprintf("%d × %d", width, height)})
				}
				if microseconds > 0 && frames > 0 {
					seconds := float64(microseconds) * float64(frames) / 1_000_000
					fields = append(fields, Field{Label: "Duration", Value: FormatDuration(seconds)})
					fields = append(fields, Field{Label: "Frame rate", Value: fmt.Sprintf("%.2f fps", 1_000_000/float64(microseconds))})
				}
			}
		case "strh":
			if size >= 8 && string(head[body:body+4]) == "vids" {
				codec := strings.TrimSpace(string(head[body+4 : body+8]))
				if codec != "" {
					fields = append(fields, Field{Label: "Codec", Value: codec})
				}
			}
		}
		offset = body + size
		if size%2 == 1 {
			offset++
		}
	}
	return fields
}

type mp4Track struct {
	kind       string
	codec      string
	width      int
	height     int
	channels   int
	sampleRate int
	duration   float64
}

func mp4Fields(file *os.File, head []byte) []Field {
	fields := []Field{{Label: "Container", Value: "MP4"}}
	if len(head) >= 12 {
		brand := strings.TrimSpace(string(head[8:12]))
		if brand != "" {
			fields[0].Value = "MP4 (" + brand + ")"
		}
	}
	moov, ok := readMP4Box(file, "moov")
	if !ok {
		fields = append(fields, Field{Label: "Message", Value: "The moov box was not found."})
		return fields
	}
	tracks := parseMP4Tracks(moov)
	seenVideo, seenAudio := false, false
	for _, track := range tracks {
		if track.kind == "vide" && !seenVideo {
			seenVideo = true
			if track.codec != "" {
				fields = append(fields, Field{Label: "Video codec", Value: track.codec})
			}
			if track.width > 0 && track.height > 0 {
				fields = append(fields, Field{Label: "Dimensions", Value: fmt.Sprintf("%d × %d", track.width, track.height)})
			}
			if track.duration > 0 {
				fields = append(fields, Field{Label: "Duration", Value: FormatDuration(track.duration)})
			}
		}
		if track.kind == "soun" && !seenAudio {
			seenAudio = true
			if track.codec != "" {
				fields = append(fields, Field{Label: "Audio codec", Value: track.codec})
			}
			if track.channels > 0 {
				fields = append(fields, Field{Label: "Channels", Value: strconv.Itoa(track.channels)})
			}
			if track.sampleRate > 0 {
				fields = append(fields, Field{Label: "Sample rate", Value: strconv.Itoa(track.sampleRate) + " Hz"})
			}
			if !seenVideo && track.duration > 0 {
				fields = append(fields, Field{Label: "Duration", Value: FormatDuration(track.duration)})
			}
		}
	}
	if !seenVideo && !seenAudio {
		fields = append(fields, Field{Label: "Message", Value: "No audio or video track was found."})
	}
	return fields
}

func readMP4Box(file *os.File, wanted string) ([]byte, bool) {
	stat, err := file.Stat()
	if err != nil {
		return nil, false
	}
	size := stat.Size()
	offset := int64(0)
	for offset+8 <= size {
		header := make([]byte, 16)
		count, err := file.ReadAt(header, offset)
		if err != nil && err != io.EOF {
			return nil, false
		}
		header = header[:count]
		if len(header) < 8 {
			return nil, false
		}
		boxSize := int64(binary.BigEndian.Uint32(header[:4]))
		boxType := string(header[4:8])
		headerSize := int64(8)
		switch boxSize {
		case 1:
			if len(header) < 16 {
				return nil, false
			}
			boxSize = int64(binary.BigEndian.Uint64(header[8:16]))
			headerSize = 16
		case 0:
			boxSize = size - offset
		}
		if boxSize < headerSize || offset+boxSize > size {
			return nil, false
		}
		if boxType == wanted {
			if boxSize > 32<<20 {
				return nil, false
			}
			data := make([]byte, boxSize)
			if _, err := file.ReadAt(data, offset); err != nil {
				return nil, false
			}
			return data[headerSize:], true
		}
		offset += boxSize
	}
	return nil, false
}

func parseMP4Tracks(moov []byte) []mp4Track {
	movieDuration, movieScale := mp4MovieDuration(moov)
	tracks := make([]mp4Track, 0, 2)
	for _, box := range mp4Children(moov) {
		if box.kind != "trak" {
			continue
		}
		track := mp4Track{}
		track.duration = mp4TrackDuration(box.data, movieScale)
		if track.duration == 0 {
			track.duration = movieDuration
		}
		parseMP4TrackBox(box.data, &track)
		tracks = append(tracks, track)
	}
	return tracks
}

func mp4MovieDuration(moov []byte) (float64, int) {
	for _, box := range mp4Children(moov) {
		if box.kind != "mvhd" || len(box.data) < 20 {
			continue
		}
		version := box.data[0]
		if version == 1 && len(box.data) >= 32 {
			scale := int(binary.BigEndian.Uint32(box.data[20:]))
			duration := binary.BigEndian.Uint64(box.data[24:])
			if scale > 0 {
				return float64(duration) / float64(scale), scale
			}
		}
		scale := int(binary.BigEndian.Uint32(box.data[12:]))
		duration := binary.BigEndian.Uint32(box.data[16:])
		if scale > 0 {
			return float64(duration) / float64(scale), scale
		}
		break
	}
	return 0, 0
}

type mp4Box struct {
	kind string
	data []byte
}

func mp4Children(data []byte) []mp4Box {
	boxes := []mp4Box{}
	for offset := 0; offset+8 <= len(data); {
		size := int(binary.BigEndian.Uint32(data[offset:]))
		kind := string(data[offset+4 : offset+8])
		header := 8
		if size == 1 {
			if offset+16 > len(data) {
				break
			}
			size = int(binary.BigEndian.Uint64(data[offset+8:]))
			header = 16
		} else if size == 0 {
			size = len(data) - offset
		}
		if size < header || offset+size > len(data) {
			break
		}
		boxes = append(boxes, mp4Box{kind: kind, data: data[offset+header : offset+size]})
		offset += size
	}
	return boxes
}

func mp4TrackDuration(trak []byte, movieScale int) float64 {
	for _, box := range mp4Children(trak) {
		if box.kind != "tkhd" || len(box.data) < 24 {
			continue
		}
		version := box.data[0]
		var duration uint64
		if version == 1 && len(box.data) >= 36 {
			duration = binary.BigEndian.Uint64(box.data[28:])
		} else {
			duration = uint64(binary.BigEndian.Uint32(box.data[20:]))
		}
		if movieScale > 0 && duration > 0 {
			return float64(duration) / float64(movieScale)
		}
	}
	return 0
}

func parseMP4TrackBox(trak []byte, track *mp4Track) {
	for _, box := range mp4Children(trak) {
		if box.kind == "mdia" {
			parseMP4Media(box.data, track)
		}
	}
}

func parseMP4Media(mdia []byte, track *mp4Track) {
	for _, box := range mp4Children(mdia) {
		switch box.kind {
		case "hdlr":
			if len(box.data) >= 12 {
				track.kind = string(box.data[8:12])
			}
		case "minf":
			for _, child := range mp4Children(box.data) {
				if child.kind != "stbl" {
					continue
				}
				for _, entry := range mp4Children(child.data) {
					if entry.kind == "stsd" {
						parseMP4SampleDescription(entry.data, track)
					}
				}
			}
		}
	}
}

func parseMP4SampleDescription(data []byte, track *mp4Track) {
	if len(data) < 16 {
		return
	}
	offset := 8
	entrySize := int(binary.BigEndian.Uint32(data[offset:]))
	if entrySize < 16 || offset+entrySize > len(data) {
		return
	}
	entry := data[offset : offset+entrySize]
	codec := string(entry[4:8])
	track.codec = strings.TrimSpace(codec)
	switch track.kind {
	case "vide":
		if len(entry) >= 36 {
			track.width = int(binary.BigEndian.Uint16(entry[32:]))
			track.height = int(binary.BigEndian.Uint16(entry[34:]))
		}
	case "soun":
		if len(entry) >= 36 {
			track.channels = int(binary.BigEndian.Uint16(entry[24:]))
			track.sampleRate = int(binary.BigEndian.Uint32(entry[32:]) >> 16)
		}
	}
}

func matroskaFields(head []byte) []Field {
	fields := []Field{{Label: "Container", Value: "Matroska / WebM"}}
	codecs := map[string]string{
		"V_MPEG4/ISO/AVC": "H.264", "V_MPEGH/ISO/HEVC": "H.265",
		"V_VP8": "VP8", "V_VP9": "VP9", "V_AV1": "AV1",
		"A_AAC": "AAC", "A_OPUS": "Opus", "A_VORBIS": "Vorbis",
		"A_FLAC": "FLAC", "A_MPEG/L3": "MP3",
	}
	for code, name := range codecs {
		if bytes.Contains(head, []byte(code)) {
			var label string
			if strings.HasPrefix(code, "V_") {
				label = "Video codec"
			} else {
				label = "Audio codec"
				if fields[0].Value == "Matroska / WebM" {
					fields[0].Value = "WebM / Matroska"
				}
			}
			if !hasField(fields, label) {
				fields = append(fields, Field{Label: label, Value: name})
			}
		}
	}
	if seconds, ok := matroskaDuration(head); ok {
		fields = append(fields, Field{Label: "Duration", Value: FormatDuration(seconds)})
	}
	if width, height, ok := matroskaDimensions(head); ok {
		fields = append(fields, Field{Label: "Dimensions", Value: fmt.Sprintf("%d × %d", width, height)})
	}
	return fields
}

func matroskaDuration(data []byte) (float64, bool) {
	marker := []byte{0x15, 0x49, 0xa9, 0x66} // Segment Info
	index := bytes.Index(data, marker)
	if index < 0 {
		return 0, false
	}
	for offset := index; offset+12 < len(data) && offset < index+64; offset++ {
		if data[offset] == 0x44 && data[offset+1] == 0x89 {
			size := int(data[offset+2] & 0x7f)
			start := offset + 3
			switch size {
			case 4:
				bits := binary.BigEndian.Uint32(data[start:])
				return float64(math.Float32frombits(bits)), true
			case 8:
				bits := binary.BigEndian.Uint64(data[start:])
				return math.Float64frombits(bits), true
			}
		}
	}
	return 0, false
}

func matroskaDimensions(data []byte) (int, int, bool) {
	width, height := 0, 0
	for offset := 0; offset+3 < len(data); offset++ {
		if data[offset] == 0xb0 && width == 0 { // PixelWidth
			if size, start, ok := ebmlSize(data, offset+1); ok && size == 2 && start+2 <= len(data) {
				width = int(binary.BigEndian.Uint16(data[start:]))
			}
		}
		if data[offset] == 0xba && height == 0 { // PixelHeight
			if size, start, ok := ebmlSize(data, offset+1); ok && size == 2 && start+2 <= len(data) {
				height = int(binary.BigEndian.Uint16(data[start:]))
			}
		}
	}
	return width, height, width > 0 && height > 0
}

func ebmlSize(data []byte, offset int) (int, int, bool) {
	if offset >= len(data) {
		return 0, 0, false
	}
	first := data[offset]
	length := 0
	for mask := byte(0x80); mask > 0; mask >>= 1 {
		length++
		if first&mask != 0 {
			break
		}
	}
	if length == 0 || length > 8 || offset+length > len(data) {
		return 0, 0, false
	}
	value := int(first & (0x7f >> (length - 1)))
	for index := 1; index < length; index++ {
		value = value<<8 | int(data[offset+index])
	}
	return value, offset + length, true
}

func hasField(fields []Field, label string) bool {
	for _, field := range fields {
		if field.Label == label {
			return true
		}
	}
	return false
}
