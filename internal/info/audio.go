package info

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"
)

func isAudio(head []byte) bool {
	switch {
	case len(head) > 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return true
	case bytes.HasPrefix(head, []byte("ID3")):
		return true
	case len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0:
		return true
	case bytes.HasPrefix(head, []byte("fLaC")):
		return true
	case bytes.HasPrefix(head, []byte("OggS")):
		return len(head) > 28 && (string(head[28:35]) == "\x01vorbis" || string(head[28:36]) == "OpusHead")
	}
	return false
}

func audioFields(file *os.File, head []byte) []Field {
	switch {
	case len(head) > 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return wavFields(head)
	case bytes.HasPrefix(head, []byte("fLaC")):
		return flacFields(head)
	case bytes.HasPrefix(head, []byte("OggS")):
		return oggFields(file, head)
	}
	return mp3Fields(file, head)
}

func wavFields(head []byte) []Field {
	fields := []Field{{Label: "Audio", Value: "WAV"}}
	offset := 12
	channels, rate, bits := 0, 0, 0
	byteRate := 0
	for offset+8 <= len(head) {
		id := string(head[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(head[offset+4:]))
		body := offset + 8
		if size < 0 {
			break
		}
		switch id {
		case "fmt ":
			if size >= 16 && body+16 <= len(head) {
				channels = int(binary.LittleEndian.Uint16(head[body+2:]))
				rate = int(binary.LittleEndian.Uint32(head[body+4:]))
				byteRate = int(binary.LittleEndian.Uint32(head[body+8:]))
				bits = int(binary.LittleEndian.Uint16(head[body+14:]))
			}
		case "data":
			if byteRate > 0 {
				fields = append(fields, Field{Label: "Duration", Value: FormatDuration(float64(size) / float64(byteRate))})
				fields = append(fields, Field{Label: "Bitrate", Value: fmt.Sprintf("%d kbps", byteRate*8/1000)})
			}
		}
		if body+size > len(head) {
			break
		}
		offset = body + size
		if size%2 == 1 {
			offset++
		}
	}
	if channels > 0 {
		fields = append(fields, Field{Label: "Channels", Value: strconv.Itoa(channels)})
	}
	if rate > 0 {
		fields = append(fields, Field{Label: "Sample rate", Value: strconv.Itoa(rate) + " Hz"})
	}
	if bits > 0 {
		fields = append(fields, Field{Label: "Bit depth", Value: strconv.Itoa(bits) + " bit"})
	}
	return fields
}

func mp3Fields(file *os.File, head []byte) []Field {
	fields := []Field{{Label: "Audio", Value: "MPEG audio"}}
	tags := map[string]string{}
	offset := 0
	if bytes.HasPrefix(head, []byte("ID3")) && len(head) > 10 {
		size := synchsafe(head[6:10])
		offset = 10 + size
		parseID3(head[10:minInt(len(head), offset)], tags)
	}
	if offset >= len(head) {
		offset = 0
	}
	frame := -1
	for index := offset; index+4 <= len(head); index++ {
		if head[index] == 0xff && head[index+1]&0xe0 == 0xe0 && head[index+2]&0xfc != 0 {
			frame = index
			break
		}
	}
	if frame < 0 {
		fields = append(fields, Field{Label: "Codec", Value: "MPEG audio (frame not found)"})
		return fields
	}
	versionBits := int((head[frame+1] >> 3) & 0x03)
	layerBits := int((head[frame+1] >> 1) & 0x03)
	bitrateIndex := int(head[frame+2] >> 4)
	rateIndex := int((head[frame+2] >> 2) & 0x03)
	versions := []string{"MPEG 2.5", "", "MPEG 2", "MPEG 1"}
	layers := []string{"", "Layer III", "Layer II", "Layer I"}
	fields = append(fields, Field{Label: "Codec", Value: strings.TrimSpace(versions[versionBits] + " " + layers[layerBits])})
	rates := [4][]int{{}, {11025, 12000, 8000}, {22050, 24000, 16000}, {44100, 48000, 32000}}
	if rateIndex < 3 {
		rate := 0
		if versionBits < len(rates) && len(rates[versionBits]) > rateIndex {
			rate = rates[versionBits][rateIndex]
		}
		if rate > 0 {
			fields = append(fields, Field{Label: "Sample rate", Value: strconv.Itoa(rate) + " Hz"})
		}
		if bitrate := mp3Bitrate(versionBits, layerBits, bitrateIndex); bitrate > 0 {
			fields = append(fields, Field{Label: "Bitrate", Value: strconv.Itoa(bitrate) + " kbps"})
			if stat, err := file.Stat(); err == nil && rate > 0 {
				seconds := float64(stat.Size()*8) / float64(bitrate*1000)
				fields = append(fields, Field{Label: "Duration", Value: FormatDuration(seconds)})
			}
		}
	}
	mono := (head[frame+3] >> 6) == 3
	channels := "2"
	if mono {
		channels = "1"
	}
	fields = append(fields, Field{Label: "Channels", Value: channels})
	appendTags(&fields, tags)
	return fields
}

func mp3Bitrate(version, layer, index int) int {
	if index <= 0 || index >= 15 {
		return 0
	}
	// MPEG 1, Layer III; other combinations use the closest standard table.
	v1l3 := []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	v1l2 := []int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384}
	v2l3 := []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
	switch {
	case version == 3 && layer == 1:
		return v1l2[index]
	case version == 3:
		return v1l3[index]
	default:
		return v2l3[index]
	}
}

func parseID3(data []byte, tags map[string]string) {
	index := 0
	for index+10 <= len(data) {
		id := string(data[index : index+4])
		if !isAlphaID(id) {
			break
		}
		size := int(binary.BigEndian.Uint32(data[index+4:]))
		if size <= 0 || index+10+size > len(data) {
			break
		}
		body := data[index+10 : index+10+size]
		index += 10 + size
		name := map[string]string{
			"TIT2": "Title", "TPE1": "Artist", "TALB": "Album",
			"TDRC": "Year", "TYER": "Year", "TRCK": "Track", "TCON": "Genre",
		}[id]
		if name == "" || len(body) < 2 {
			continue
		}
		encoding := body[0]
		text := body[1:]
		value := ""
		switch encoding {
		case 0:
			value = string(text)
		case 1:
			value = decodeUTF16(text)
		case 2:
			value = decodeUTF16BE(text)
		case 3:
			value = string(text)
		}
		if value != "" {
			tags[name] = strings.TrimRight(value, "\x00")
		}
	}
}

func decodeUTF16(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	little := data[0] == 0xff && data[1] == 0xfe
	if data[0] == 0xfe && data[1] == 0xff {
		little = false
		data = data[2:]
	} else if little {
		data = data[2:]
	}
	values := make([]uint16, 0, len(data)/2)
	for index := 0; index+1 < len(data); index += 2 {
		if little {
			values = append(values, binary.LittleEndian.Uint16(data[index:]))
		} else {
			values = append(values, binary.BigEndian.Uint16(data[index:]))
		}
	}
	return string(utf16.Decode(values))
}

func decodeUTF16BE(data []byte) string {
	values := make([]uint16, 0, len(data)/2)
	for index := 0; index+1 < len(data); index += 2 {
		values = append(values, binary.BigEndian.Uint16(data[index:]))
	}
	return string(utf16.Decode(values))
}

func isAlphaID(id string) bool {
	for _, char := range id {
		if (char < 'A' || char > 'Z') && (char < '0' || char > '9') {
			return false
		}
	}
	return true
}

func synchsafe(data []byte) int {
	if len(data) < 4 {
		return 0
	}
	return int(data[0]&0x7f)<<21 | int(data[1]&0x7f)<<14 | int(data[2]&0x7f)<<7 | int(data[3]&0x7f)
}

func flacFields(head []byte) []Field {
	fields := []Field{{Label: "Audio", Value: "FLAC"}}
	offset := 4
	for offset+4 <= len(head) {
		header := head[offset]
		last := header&0x80 != 0
		kind := header & 0x7f
		size := int(head[offset+1])<<16 | int(head[offset+2])<<8 | int(head[offset+3])
		body := offset + 4
		if size < 0 || body+size > len(head) {
			break
		}
		switch kind {
		case 0:
			if size >= 18 {
				stream := head[body : body+18]
				rate := int(stream[10])<<12 | int(stream[11])<<4 | int(stream[12])>>4
				channels := int(stream[12]>>1&0x07) + 1
				bits := int(stream[12]&0x01)<<4 | int(stream[13])>>4
				bits++
				total := int64(stream[13]&0x0f)<<32 | int64(binary.BigEndian.Uint32(stream[14:18]))
				if rate > 0 {
					fields = append(fields,
						Field{Label: "Sample rate", Value: strconv.Itoa(rate) + " Hz"},
						Field{Label: "Channels", Value: strconv.Itoa(channels)},
						Field{Label: "Bit depth", Value: strconv.Itoa(bits) + " bit"},
						Field{Label: "Duration", Value: FormatDuration(float64(total) / float64(rate))},
					)
				}
			}
		case 4:
			parseVorbisComment(head[body:body+size], fields)
		}
		offset = body + size
		if last {
			break
		}
	}
	return fields
}

func parseVorbisComment(data []byte, fields []Field) []Field {
	if len(data) < 8 {
		return fields
	}
	length := int(binary.LittleEndian.Uint32(data))
	offset := 4 + length
	if offset+4 > len(data) {
		return fields
	}
	count := int(binary.LittleEndian.Uint32(data[offset:]))
	offset += 4
	tags := map[string]string{}
	for index := 0; index < count && offset+4 <= len(data); index++ {
		size := int(binary.LittleEndian.Uint32(data[offset:]))
		offset += 4
		if size < 0 || offset+size > len(data) {
			break
		}
		comment := string(data[offset : offset+size])
		offset += size
		key, value, ok := strings.Cut(comment, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "TITLE":
			tags["Title"] = value
		case "ARTIST":
			tags["Artist"] = value
		case "ALBUM":
			tags["Album"] = value
		case "DATE":
			tags["Year"] = value
		}
	}
	appendTags(&fields, tags)
	return fields
}

func oggFields(file *os.File, head []byte) []Field {
	fields := make([]Field, 0, 6)
	channels := 0
	rate := 0
	if len(head) > 28 && string(head[28:35]) == "\x01vorbis" && len(head) >= 40 {
		fields = append(fields, Field{Label: "Audio", Value: "Ogg Vorbis"})
		channels = int(head[39])
		rate = int(binary.LittleEndian.Uint32(head[40:44]))
		if len(head) >= 52 {
			nominal := int(int32(binary.LittleEndian.Uint32(head[48:52])))
			if nominal > 0 {
				fields = append(fields, Field{Label: "Bitrate", Value: fmt.Sprintf("%d kbps", nominal/1000)})
			}
		}
	} else if len(head) > 36 && string(head[28:36]) == "OpusHead" {
		fields = append(fields, Field{Label: "Audio", Value: "Ogg Opus"})
		channels = int(head[37])
		rate = int(binary.LittleEndian.Uint32(head[40:44]))
		if rate == 0 {
			rate = 48000
		}
	} else {
		return []Field{{Label: "Audio", Value: "Ogg"}}
	}
	if channels > 0 {
		fields = append(fields, Field{Label: "Channels", Value: strconv.Itoa(channels)})
	}
	if rate > 0 {
		fields = append(fields, Field{Label: "Sample rate", Value: strconv.Itoa(rate) + " Hz"})
		if granule, ok := lastOggGranule(file); ok && granule > 0 {
			fields = append(fields, Field{Label: "Duration", Value: FormatDuration(float64(granule) / float64(rate))})
		}
	}
	return fields
}

func lastOggGranule(file *os.File) (uint64, bool) {
	stat, err := file.Stat()
	if err != nil {
		return 0, false
	}
	size := stat.Size()
	window := int64(64 * 1024)
	if size < window {
		window = size
	}
	if window <= 0 {
		return 0, false
	}
	buffer := make([]byte, window)
	if _, err := file.ReadAt(buffer, size-window); err != nil && err != io.EOF {
		return 0, false
	}
	for index := len(buffer) - 27; index >= 0; index-- {
		if string(buffer[index:index+4]) == "OggS" {
			return binary.LittleEndian.Uint64(buffer[index+6 : index+14]), true
		}
	}
	return 0, false
}

func appendTags(fields *[]Field, tags map[string]string) {
	for _, label := range []string{"Title", "Artist", "Album", "Year", "Track", "Genre"} {
		if value := tags[label]; value != "" {
			*fields = append(*fields, Field{Label: label, Value: value})
		}
	}
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
