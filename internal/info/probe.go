package info

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func detectMIME(head []byte, path string) string {
	detected := http.DetectContentType(head)
	if detected != "application/octet-stream" {
		return detected
	}
	if mime, ok := archiveMIME(head); ok {
		return mime
	}
	if mime, ok := extensionMIME(filepath.Ext(path)); ok {
		return mime
	}
	if len(head) > 0 && utf8.Valid(head) && !bytes.ContainsRune(head, 0) {
		return "text/plain; charset=utf-8"
	}
	return detected
}

func detectKind(file *os.File, head []byte, path string) (string, []Field) {
	switch {
	case isArchive(head):
		return "Archive", archiveFields(head)
	case isExecutable(head):
		return "Executable", executableFields(head)
	case isImage(head):
		if fields, ok := imageFields(head); ok {
			return "Image", fields
		}
		return "Image", []Field{{Label: "Format", Value: "unrecognized image header"}}
	case isAudio(head):
		return "Audio", audioFields(file, head)
	case isVideo(head):
		return "Video", videoFields(file, head)
	}
	content := Content{MIME: detectMIME(head, path)}
	if strings.HasPrefix(content.MIME, "text/") {
		return "Text", []Field{{Label: "Encoding", Value: "UTF-8"}}
	}
	return "Binary", nil
}

func isArchive(head []byte) bool {
	_, ok := archiveMIME(head)
	return ok
}

func archiveMIME(head []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(head, []byte("PK\x03\x04")), bytes.HasPrefix(head, []byte("PK\x05\x06")):
		return "application/zip", true
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		return "application/gzip", true
	case bytes.HasPrefix(head, []byte("BZh")):
		return "application/x-bzip2", true
	case bytes.HasPrefix(head, []byte{0xfd, '7', 'z', 'X', 'Z', 0x00}):
		return "application/x-xz", true
	case bytes.HasPrefix(head, []byte("7z\xbc\xaf\x27\x1c")):
		return "application/x-7z-compressed", true
	case bytes.HasPrefix(head, []byte("Rar!\x1a\x07")):
		return "application/vnd.rar", true
	case len(head) > 262 && string(head[257:262]) == "ustar":
		return "application/x-tar", true
	case bytes.HasPrefix(head, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		return "application/zstd", true
	}
	return "", false
}

func archiveFields(head []byte) []Field {
	mime, _ := archiveMIME(head)
	format := "unknown"
	switch mime {
	case "application/zip":
		format = "ZIP"
	case "application/gzip":
		format = "gzip"
	case "application/x-bzip2":
		format = "bzip2"
	case "application/x-xz":
		format = "xz"
	case "application/x-7z-compressed":
		format = "7-Zip"
	case "application/vnd.rar":
		format = "RAR"
	case "application/x-tar":
		format = "tar"
	case "application/zstd":
		format = "Zstandard"
	}
	return []Field{{Label: "Archive", Value: format}}
}

func isExecutable(head []byte) bool {
	if bytes.HasPrefix(head, []byte("\x7fELF")) {
		return true
	}
	if len(head) >= 2 && head[0] == 'M' && head[1] == 'Z' {
		return true
	}
	if len(head) >= 4 {
		magic := binary.BigEndian.Uint32(head[:4])
		switch magic {
		case 0xfeedface, 0xfeedfacf, 0xcefaedfe, 0xcffaedfe, 0xcafebabe:
			return true
		}
	}
	if bytes.HasPrefix(head, []byte("\x00asm")) || bytes.HasPrefix(head, []byte("\xca\xfe\xba\xbe")) {
		return true
	}
	return false
}

func executableFields(head []byte) []Field {
	fields := []Field{}
	switch {
	case bytes.HasPrefix(head, []byte("\x7fELF")):
		fields = append(fields, Field{Label: "Format", Value: "ELF"})
		if len(head) > 20 {
			class := "32-bit"
			if head[4] == 2 {
				class = "64-bit"
			}
			var order binary.ByteOrder = binary.LittleEndian
			if head[5] == 2 {
				order = binary.BigEndian
			}
			machine := order.Uint16(head[18:20])
			fields = append(fields,
				Field{Label: "Architecture", Value: machineName(machine)},
				Field{Label: "Class", Value: class},
			)
		}
	case len(head) >= 2 && head[0] == 'M' && head[1] == 'Z':
		fields = append(fields, Field{Label: "Format", Value: "PE"})
		if len(head) > 0x40 {
			offset := int(binary.LittleEndian.Uint32(head[0x3c:]))
			if offset > 0 && offset+24 <= len(head) && string(head[offset:offset+4]) == "PE\x00\x00" {
				machine := binary.LittleEndian.Uint16(head[offset+4:])
				fields = append(fields, Field{Label: "Architecture", Value: machineName(machine)})
				switch binary.LittleEndian.Uint16(head[offset+24:]) {
				case 0x20b:
					fields = append(fields, Field{Label: "Class", Value: "64-bit"})
				case 0x10b:
					fields = append(fields, Field{Label: "Class", Value: "32-bit"})
				}
			}
		}
	case len(head) >= 4 && isMachO(binary.BigEndian.Uint32(head[:4])):
		fields = append(fields, Field{Label: "Format", Value: "Mach-O"})
	case len(head) >= 4 && binary.BigEndian.Uint32(head[:4]) == 0xcafebabe:
		fields = append(fields, Field{Label: "Format", Value: "Mach-O universal binary"})
	case bytes.HasPrefix(head, []byte("\x00asm")):
		fields = append(fields, Field{Label: "Format", Value: "WebAssembly"})
	case bytes.HasPrefix(head, []byte("\xca\xfe\xba\xbe")):
		fields = append(fields, Field{Label: "Format", Value: "Java class"})
	}
	return fields
}

func machineName(machine uint16) string {
	names := map[uint16]string{
		0x03: "x86", 0x3e: "x86-64",
		0x28: "ARM", 0xb7: "ARM64",
		0x14c: "x86", 0x8664: "x86-64", 0xaa64: "ARM64",
		0x1c0: "ARM", 0x1c4: "ARM Thumb",
		0x102: "PowerPC", 0x1f0: "PowerPC64",
		0x1024: "MIPS", 0x08: "MIPS",
	}
	if name, ok := names[machine]; ok {
		return name
	}
	return "machine 0x" + strings.ToUpper(hex16(machine))
}

func isMachO(magic uint32) bool {
	switch magic {
	case 0xfeedface, 0xfeedfacf, 0xcefaedfe, 0xcffaedfe:
		return true
	}
	return false
}

func hex16(value uint16) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[value>>12&0xf], digits[value>>8&0xf], digits[value>>4&0xf], digits[value&0xf]})
}

func extensionMIME(extension string) (string, bool) {
	mimes := map[string]string{
		".txt": "text/plain; charset=utf-8", ".md": "text/markdown; charset=utf-8",
		".json": "application/json", ".xml": "application/xml",
		".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8",
		".js": "text/javascript; charset=utf-8", ".go": "text/plain; charset=utf-8",
		".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
		".gif": "image/gif", ".bmp": "image/bmp", ".webp": "image/webp",
		".tif": "image/tiff", ".tiff": "image/tiff", ".svg": "image/svg+xml",
		".mp3": "audio/mpeg", ".wav": "audio/wav", ".flac": "audio/flac",
		".ogg": "audio/ogg", ".m4a": "audio/mp4", ".aac": "audio/aac",
		".mp4": "video/mp4", ".m4v": "video/mp4", ".mkv": "video/x-matroska",
		".webm": "video/webm", ".avi": "video/x-msvideo", ".mov": "video/quicktime",
		".pdf": "application/pdf", ".zip": "application/zip", ".gz": "application/gzip",
		".tar": "application/x-tar", ".7z": "application/x-7z-compressed",
		".rar": "application/vnd.rar", ".exe": "application/vnd.microsoft.portable-executable",
		".dll": "application/vnd.microsoft.portable-executable", ".so": "application/x-sharedlib",
	}
	mime, ok := mimes[strings.ToLower(extension)]
	return mime, ok
}
