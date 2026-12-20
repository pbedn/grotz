package blorb

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestLoadExecutableAndPictures(t *testing.T) {
	var pngData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	file := []byte("FORM\x00\x00\x00\x00IFRS")
	index := []byte{0, 0, 0, 2}
	index = append(index, []byte("Exec\x00\x00\x00\x00\x00\x00\x00\x30")...)
	index = append(index, []byte("Pict\x00\x00\x00\x07\x00\x00\x00\x3a")...)
	add := func(kind string, data []byte) {
		file = append(file, kind...)
		file = binary.BigEndian.AppendUint32(file, uint32(len(data)))
		file = append(file, data...)
		if len(data)%2 != 0 {
			file = append(file, 0)
		}
	}
	add("RIdx", index)
	add("ZCOD", []byte{3})
	add("PNG ", pngData.Bytes())
	add("APal", binary.BigEndian.AppendUint32(nil, 7))
	add("SNam", []byte{0, 'O', 0, 'l', 0, 'd'})
	metadataStart := len(file)
	add("IFmd", []byte(`<ifindex><story><bibliographic><title>A New Story</title></bibliographic></story></ifindex>`))
	binary.BigEndian.PutUint32(file[4:], uint32(len(file)-8))
	a, err := Load(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := a.Picture(7)
	if !ok || p.Width != 3 || p.Height != 2 || !bytes.Equal(a.Executable, []byte{3}) || !a.adaptive[7] || a.StoryTitle != "A New Story" {
		t.Fatalf("picture %v present %t, executable %v", p, ok, a.Executable)
	}
	if decoded, err := p.Image(); err != nil || decoded.Bounds() != img.Bounds() {
		t.Fatalf("decoded image = %v, error %v", decoded, err)
	}
	file[47]++ // Point the picture index at the middle of its chunk.
	if _, err := Load(bytes.NewReader(file)); err == nil {
		t.Fatal("invalid resource offset accepted")
	}
	withoutPictures, err := LoadWithoutPictures(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(withoutPictures.Executable, a.Executable) || withoutPictures.StoryTitle != a.StoryTitle {
		t.Fatalf("graphics-free loading returned executable %v", withoutPictures.Executable)
	}
	file[metadataStart+8] = '!'
	legacy, err := LoadWithoutPictures(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if legacy.StoryTitle != "Old" {
		t.Fatalf("legacy title = %q", legacy.StoryTitle)
	}
}
