package blorb

import (
	"encoding/binary"
	"encoding/xml"
	"strings"
	"unicode/utf16"
)

func metadataTitle(data []byte) string {
	var metadata struct {
		XMLName xml.Name `xml:"ifindex"`
		Stories []struct {
			Title string `xml:"bibliographic>title"`
		} `xml:"story"`
	}
	if len(data) > 512<<10 || xml.Unmarshal(data, &metadata) != nil || len(metadata.Stories) != 1 {
		return ""
	}
	return strings.TrimSpace(metadata.Stories[0].Title)
}

func storyName(data []byte) string {
	if len(data)%2 != 0 || len(data) > 8192 {
		return ""
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.BigEndian.Uint16(data[i*2:])
	}
	return strings.Trim(string(utf16.Decode(units)), "\uFEFF\x00 \r\n\t")
}
