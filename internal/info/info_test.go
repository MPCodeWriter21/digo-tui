package info

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCollectMetadata(t *testing.T) {
	path := writeFixture(t, "sample.txt", []byte("hello"))
	metadata, err := Collect(path)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if metadata.Name != "sample.txt" || metadata.Extension != "txt" || metadata.Size != 5 {
		t.Fatalf("metadata = %+v", metadata)
	}
	if metadata.ReadOnly || metadata.Symlink {
		t.Fatalf("unexpected flags: %+v", metadata)
	}
	if metadata.ModTime.IsZero() {
		t.Fatal("modification time missing")
	}
}

func TestProbeMIMEAndArchive(t *testing.T) {
	zipPath := writeFixture(t, "bundle.zip", append([]byte("PK\x03\x04"), make([]byte, 32)...))
	content := Probe(zipPath)
	if content.Kind != "Archive" || content.MIME != "application/zip" {
		t.Fatalf("zip = %+v", content)
	}

	textPath := writeFixture(t, "note.txt", []byte("plain text"))
	content = Probe(textPath)
	if content.Kind != "Text" || !strings.HasPrefix(content.MIME, "text/plain") {
		t.Fatalf("text = %+v", content)
	}
}

func TestProbeExecutables(t *testing.T) {
	elf := make([]byte, 64)
	copy(elf, "\x7fELF")
	elf[4] = 2
	elf[5] = 1
	binary.LittleEndian.PutUint16(elf[16:], 2)
	binary.LittleEndian.PutUint16(elf[18:], 0x3e)
	content := Probe(writeFixture(t, "tool", elf))
	if content.Kind != "Executable" || !hasField(content.Fields, "Architecture") {
		t.Fatalf("elf = %+v", content)
	}

	pe := make([]byte, 256)
	copy(pe, "MZ")
	binary.LittleEndian.PutUint32(pe[0x3c:], 0x80)
	copy(pe[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(pe[0x84:], 0x8664)
	binary.LittleEndian.PutUint16(pe[0x98:], 0x20b)
	content = Probe(writeFixture(t, "app.exe", pe))
	if content.Kind != "Executable" || !strings.Contains(fieldValue(content.Fields, "Format"), "PE") {
		t.Fatalf("pe = %+v", content)
	}

	macho := make([]byte, 64)
	binary.BigEndian.PutUint32(macho, 0xfeedfacf)
	content = Probe(writeFixture(t, "darwin-bin", macho))
	if content.Kind != "Executable" || fieldValue(content.Fields, "Format") != "Mach-O" {
		t.Fatalf("macho = %+v", content)
	}
}

func TestProbeImages(t *testing.T) {
	png := make([]byte, 32)
	copy(png, "\x89PNG\r\n\x1a\n")
	binary.BigEndian.PutUint32(png[16:], 320)
	binary.BigEndian.PutUint32(png[20:], 200)
	content := Probe(writeFixture(t, "picture.png", png))
	if content.Kind != "Image" || fieldValue(content.Fields, "Dimensions") != "320 × 200" {
		t.Fatalf("png = %+v", content)
	}

	jpeg := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x04, 0x00, 0x00, 0xff, 0xc0, 0x00, 0x11, 0x08, 0x00, 0x64, 0x00, 0xc8}
	content = Probe(writeFixture(t, "picture.jpg", jpeg))
	if content.Kind != "Image" || fieldValue(content.Fields, "Dimensions") != "200 × 100" {
		t.Fatalf("jpeg = %+v", content)
	}

	gif := []byte("GIF89a\x40\x01\xf0\x00")
	content = Probe(writeFixture(t, "picture.gif", gif))
	if content.Kind != "Image" || fieldValue(content.Fields, "Dimensions") != "320 × 240" {
		t.Fatalf("gif = %+v", content)
	}
}

func TestProbeWAV(t *testing.T) {
	data := make([]byte, 44)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 2)
	binary.LittleEndian.PutUint32(data[24:], 44100)
	binary.LittleEndian.PutUint32(data[28:], 176400)
	binary.LittleEndian.PutUint16(data[32:], 4)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], 176400)
	content := Probe(writeFixture(t, "sound.wav", data))
	if content.Kind != "Audio" || fieldValue(content.Fields, "Sample rate") != "44100 Hz" {
		t.Fatalf("wav = %+v", content)
	}
	if fieldValue(content.Fields, "Duration") != "0:01" {
		t.Fatalf("duration = %q", fieldValue(content.Fields, "Duration"))
	}
}

func TestProbeMP3Tags(t *testing.T) {
	title := append([]byte{0}, []byte("Song Title")...)
	artist := append([]byte{0}, []byte("Artist")...)
	payload := append(id3Frame("TIT2", title), id3Frame("TPE1", artist)...)
	id3 := append([]byte("ID3"), 0x04, 0, 0, 0, 0, 0, 0)
	id3[6] = byte(len(payload) >> 21 & 0x7f)
	id3[7] = byte(len(payload) >> 14 & 0x7f)
	id3[8] = byte(len(payload) >> 7 & 0x7f)
	id3[9] = byte(len(payload) & 0x7f)
	id3 = append(id3, payload...)
	frame := make([]byte, 417)
	frame[0], frame[1] = 0xff, 0xfb
	frame[2], frame[3] = 0x90, 0x64
	content := Probe(writeFixture(t, "song.mp3", append(id3, frame...)))
	if content.Kind != "Audio" || fieldValue(content.Fields, "Title") != "Song Title" {
		t.Fatalf("mp3 = %+v", content)
	}
	if fieldValue(content.Fields, "Artist") != "Artist" {
		t.Fatalf("artist missing: %+v", content.Fields)
	}
}

func id3Frame(id string, body []byte) []byte {
	frame := make([]byte, 10, 10+len(body))
	copy(frame, id)
	binary.BigEndian.PutUint32(frame[4:], uint32(len(body)))
	return append(frame, body...)
}

func TestProbeFLAC(t *testing.T) {
	data := make([]byte, 4+4+34)
	copy(data, "fLaC")
	data[4] = 0x80
	size := 34
	data[5] = byte(size >> 16)
	data[6] = byte(size >> 8)
	data[7] = byte(size)
	stream := data[8:]
	stream[10] = byte(44100 >> 12)
	stream[11] = byte((44100 >> 4) & 0xff)
	stream[12] = byte(44100&0x0f)<<4 | 1<<1
	stream[13] = 15 << 4
	binary.BigEndian.PutUint32(stream[14:], 44100)
	content := Probe(writeFixture(t, "track.flac", data))
	if content.Kind != "Audio" || fieldValue(content.Fields, "Sample rate") != "44100 Hz" {
		t.Fatalf("flac = %+v", content)
	}
}

func TestProbeMP4(t *testing.T) {
	mvhd := make([]byte, 24)
	binary.BigEndian.PutUint32(mvhd[12:], 1000)
	binary.BigEndian.PutUint32(mvhd[16:], 5000)

	tkhd := make([]byte, 24)
	binary.BigEndian.PutUint32(tkhd[20:], 5000)

	stsdEntry := make([]byte, 36)
	binary.BigEndian.PutUint32(stsdEntry, 36)
	copy(stsdEntry[4:], "avc1")
	binary.BigEndian.PutUint16(stsdEntry[32:], 1920)
	binary.BigEndian.PutUint16(stsdEntry[34:], 1080)
	stsd := append([]byte{0, 0, 0, 0, 0, 0, 0, 1}, stsdEntry...)

	hdlr := make([]byte, 12)
	copy(hdlr[8:], "vide")
	stbl := box("stbl", box("stsd", stsd))
	mdiaData := append(box("hdlr", hdlr), box("minf", stbl)...)
	trakData := append(box("tkhd", tkhd), box("mdia", mdiaData)...)
	moovData := append(box("mvhd", mvhd), box("trak", trakData)...)
	moov := box("moov", moovData)
	ftyp := box("ftyp", []byte("isom\x00\x00\x02\x00isom"))
	content := Probe(writeFixture(t, "clip.mp4", append(ftyp, moov...)))
	if content.Kind != "Video" || fieldValue(content.Fields, "Video codec") != "avc1" {
		t.Fatalf("mp4 = %+v", content)
	}
	if fieldValue(content.Fields, "Dimensions") != "1920 × 1080" {
		t.Fatalf("dimensions = %q", fieldValue(content.Fields, "Dimensions"))
	}
	if fieldValue(content.Fields, "Duration") != "0:05" {
		t.Fatalf("duration = %q", fieldValue(content.Fields, "Duration"))
	}
}

func box(kind string, data []byte) []byte {
	result := make([]byte, 8, 8+len(data))
	binary.BigEndian.PutUint32(result, uint32(8+len(data)))
	copy(result[4:], kind)
	return append(result, data...)
}

func TestSHA256(t *testing.T) {
	path := writeFixture(t, "hash.txt", []byte("abc"))
	value, err := SHA256(path)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if value != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("hash = %s", value)
	}
}

func fieldValue(fields []Field, label string) string {
	for _, field := range fields {
		if field.Label == label {
			return field.Value
		}
	}
	return ""
}
