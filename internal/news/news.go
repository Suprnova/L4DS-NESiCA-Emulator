// Package news is the pictures the game's attract-loop loading screen shows: JPEGs the calendar
// schedules, each named by its content, so a shim keeps a picture it has fetched until it changes.
package news

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/calendar"
)

// Picture is a JPEG the loading screen shows while When is open, at its own size from the
// screen's top-left corner, so a picture fills the screen only at the game's resolution.
type Picture struct {
	// Path is the file's absolute path on the server's machine.
	Path string
	// Name is the picture's name for shims: [NameOf] its data.
	Name string
	Data []byte
	When calendar.Span
}

// Load reads the picture at path, shown while when is open. The game decodes only JPEGs of three
// color components (GameUI 0x1019a680), so grayscale and CMYK pictures are refused.
func Load(path string, when calendar.Span) (Picture, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Picture{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Picture{}, err
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Picture{}, fmt.Errorf("%s is not a JPEG: %w", path, err)
	}
	if config.ColorModel == color.GrayModel || config.ColorModel == color.CMYKModel {
		return Picture{}, fmt.Errorf("%s: the game shows only color JPEGs, not grayscale or CMYK ones", path)
	}
	return Picture{Path: path, Name: NameOf(data), Data: data, When: when}, nil
}

// nameSuffix ends every picture's name.
const nameSuffix = ".jpg"

// NameOf returns the name of a picture holding data: its SHA-256 in hex and ".jpg", so a changed
// picture gets a new name.
func NameOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) + nameSuffix
}

// IsName reports whether name has the form of a picture's name, and so is safe to use as a file
// name.
func IsName(name string) bool {
	hash, found := strings.CutSuffix(name, nameSuffix)
	decoded, err := hex.DecodeString(hash)
	return found && err == nil && len(decoded) == sha256.Size && strings.ToLower(hash) == hash
}

// CheckPath reports why the game could not read a picture at path. The game takes only an
// absolute path, as it reads pictures with a path ID that matches none of its search paths
// (GameUI 0x10138ee0), and reads it in the system's code page, so only ASCII is safe.
func CheckPath(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%s is not an absolute path", path)
	}
	if strings.ContainsFunc(path, func(r rune) bool { return r > 0x7f }) {
		return fmt.Errorf("%s is not all ASCII, which the game cannot be relied on to read", path)
	}
	return nil
}

// Showing is a run of a picture: the loading screen may show it from Start until End.
type Showing struct {
	Picture    *Picture
	Start, End time.Time
}

// Schedule is the pictures the calendar schedules.
type Schedule []Picture

// Showings returns the runs open at some time from now until the next day turn: what a game
// asking at now gets, as it asks only when it connects.
func (s Schedule) Showings(now time.Time) []Showing {
	var showings []Showing
	for i := range s {
		for _, run := range s[i].When.Runs(now, calendar.NextDayTurn(now)) {
			showings = append(showings, Showing{Picture: &s[i], Start: run.Start, End: run.End})
		}
	}
	return showings
}

// ErrUnknown reports that no picture has a name.
var ErrUnknown = errors.New("news: no picture has this name")

// Picture returns the picture named name, or ErrUnknown.
func (s Schedule) Picture(name string) (*Picture, error) {
	for i := range s {
		if s[i].Name == name {
			return &s[i], nil
		}
	}
	return nil, ErrUnknown
}
