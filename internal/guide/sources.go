package guide

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"grotz/internal/story"
)

const ifdbPage = "https://ifdb.org/viewgame"

type Source struct {
	url  string
	tuid string
	ifid string
}

func (s Source) Available() bool { return s.url != "" }

func (g Guide) Online(image *story.Image) Source {
	if g.tuid != "" {
		return Source{url: ifdbPage + "?json&id=" + g.tuid, tuid: g.tuid}
	}
	if image == nil {
		return Source{}
	}
	ifid := zcodeIFID(image)
	return Source{url: ifdbPage + "?json&ifid=" + url.QueryEscape(ifid), ifid: ifid}
}

var uuidBrand = regexp.MustCompile(`UUID://([0-9A-Za-z-]{8,63})//`)

// zcodeIFID follows Treaty of Babel 2.2.3.1 for branded and legacy Z-code.
func zcodeIFID(image *story.Image) string {
	header := image.Header()
	serial := header.Serial
	if serial[0] != '8' && serial[0] != '9' && !(serial[0] == '0' && serial[1] >= '0' && serial[1] <= '5') {
		data := make([]byte, min(image.Len(), 1<<16))
		image.ReadAt(data, 0)
		if match := uuidBrand.FindSubmatch(data); match != nil {
			return strings.ToUpper(string(match[1]))
		}
	}
	for i, ch := range serial {
		if !(ch >= '0' && ch <= '9' || ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z') {
			serial[i] = '-'
		}
	}
	code := string(serial[:])
	ifid := fmt.Sprintf("ZCODE-%d-%s", header.Release, code)
	if strings.ContainsRune("012345679", rune(serial[0])) && code != "000000" && code != "999999" {
		ifid += fmt.Sprintf("-%04X", header.Checksum)
	}
	return ifid
}
