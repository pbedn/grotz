// Package guide provides player references for the Grotz frontends.
package guide

import (
	"strings"

	"grotz/internal/story"
)

type Guide struct {
	Title    string
	Intro    string
	Commands string
	Extra    string
	Manual   string
	tuid     string
}

// IsCommand recognizes the frontend command at a story line prompt.
func IsCommand(line string) bool {
	return strings.EqualFold(strings.TrimSpace(line), ":help")
}

func (g Guide) Text() string {
	sections := []string{g.Title, g.Intro, g.Commands}
	if g.Extra != "" {
		sections = append(sections, g.Extra)
	}
	if g.Manual != "" {
		sections = append(sections, "Original manual (online)\n"+g.Manual)
	}
	return strings.Join(sections, "\n\n")
}

type edition struct {
	version  byte
	release  uint16
	serial   string
	checksum uint16
}

const parserIntro = "Type a short command and press Enter. Use the names in the room description, such as EXAMINE THE LAMP. Try a compass direction to move. If the story asks what you meant, answer its question directly."

const parserCommands = `LOOK or L — Describe your surroundings.
NORTH or N, EAST or E, UP or DOWN — Move in a direction.
EXAMINE object — Inspect something in the room or in your hands.
TAKE object / DROP object — Pick up or put down an item.
INVENTORY or I — List what you are carrying.
SAVE / RESTORE — Save a position or return to a saved one.`

// StoryTitle returns the catalog title when this guide matches a known story.
func (g Guide) StoryTitle() string {
	if g.tuid == "" {
		return ""
	}
	return g.Title
}

// Lookup matches the original header so a renamed file gets the same guide.
// Unrecognized editions get a general introduction to parser games.
func Lookup(h story.Header) Guide {
	g := Guide{Intro: parserIntro, Commands: parserCommands}
	switch (edition{h.Version, h.Release, string(h.Serial[:]), h.Checksum}) {
	case edition{3, 88, "840726", 0xa129}:
		g.Title = "Zork I"
		g.tuid = "0dbnusxunq7fw5ro"
		g.Extra = zorkCommands
		g.Manual = "https://www.classic-computers.org.nz/system-80/software-manuals/manuals-Zork1.pdf"
	case edition{3, 48, "840904", 0xd899}:
		g.Title = "Zork II"
		g.tuid = "yzzm4puxyjakk8c4"
		g.Extra = zorkCommands
		g.Manual = "https://www.mocagh.org/infocom/zork2mastertronic-manual.pdf"
	case edition{3, 17, "840727", 0x2e7a}:
		g.Title = "Zork III"
		g.tuid = "vrsot1zgy1wfcdru"
		g.Extra = "SCORE — Check your progress.\nVERBOSE / BRIEF — Choose how much detail to show as you enter rooms."
		g.Manual = "https://infodoc.plover.net/manuals/zork3.pdf"
	case edition{5, 57, "871221", 0xc5ad}:
		g.Title = "Beyond Zork"
		g.tuid = "9h6o1charof548ii"
		g.Extra = "STATUS — See your character's attributes.\nMODE — Switch between the enhanced map display and the standard display.\nDIAGNOSE — Check your physical condition."
		g.Manual = "https://www.mocagh.org/infocom/beyondzork-manual.pdf"
	case edition{6, 383, "890602", 0x6f7f}, edition{6, 393, "890714", 0x791c}:
		g.Title = "Zork Zero"
		g.tuid = "17coplfu323xif76"
		g.Extra = "MAP — Open the game's map.\nMODE — Switch the game's display mode.\nHINT — Open the story's own hints, which may reveal puzzle solutions."
		g.Manual = "https://curiousdannii.github.io/infocom-frotz/zork0.pdf"
	case edition{3, 59, "851108", 0x7378}, edition{5, 31, "871119", 0x410d}:
		g.Title = "The Hitchhiker's Guide to the Galaxy"
		g.tuid = "ouv80gvsl32xlion"
		g.Extra = "FOOTNOTE number — Read a footnote when the story refers to it.\nWAIT — Let time pass in the story."
		g.Manual = "https://www.classic-computers.org.nz/system-80/software-manuals/manuals-Hitchhikers-Guide-to-the-Galaxy.pdf"
	default:
		g.Title = "Getting Started"
		g.Intro = "Grotz has no guide for this story release. These are common parser commands, and exact wording and availability vary by story.\n\n" + parserIntro
	}
	return g
}

const zorkCommands = "SCORE — Check your score and move count.\nVERBOSE / BRIEF — Choose how much detail to show as you enter rooms."
