package news_test

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/calendar"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/news"
)

// writeJPEG writes img as a JPEG into a new folder and returns its path.
func writeJPEG(t *testing.T, img image.Image) string {
	t.Helper()
	var data bytes.Buffer
	if err := jpeg.Encode(&data, img, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "picture.jpg")
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad_ColorJPEG_IsNamedByItsContent(t *testing.T) {
	path := writeJPEG(t, image.NewRGBA(image.Rect(0, 0, 16, 9)))

	picture, err := news.Load(path, calendar.Span{})

	if err != nil || picture.Name != news.NameOf(picture.Data) || !news.IsName(picture.Name) || picture.Path != path {
		t.Fatalf("Load() = %+v, %v", picture, err)
	}
}

func TestLoad_GrayscaleJPEG_IsRefused(t *testing.T) {
	path := writeJPEG(t, image.NewGray(image.Rect(0, 0, 16, 9)))

	_, err := news.Load(path, calendar.Span{})

	if err == nil || !strings.Contains(err.Error(), "color") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestLoad_NotAJPEG_IsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "picture.jpg")
	if err := os.WriteFile(path, []byte("not a picture"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := news.Load(path, calendar.Span{})

	if err == nil {
		t.Fatal("Load() accepted a file that is not a JPEG")
	}
}

func TestIsName_OnlyHashNames(t *testing.T) {
	name := news.NameOf([]byte("picture"))
	tests := map[string]bool{
		name:                                true,
		strings.ToUpper(name[:64]) + ".jpg": false,
		name[2:]:                            false,
		strings.TrimSuffix(name, ".jpg"):    false,
		`..\` + name:                        false,
	}

	for text, want := range tests {
		if got := news.IsName(text); got != want {
			t.Errorf("IsName(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestCheckPath_NeedsAnAbsoluteASCIIPath(t *testing.T) {
	absolute, err := filepath.Abs("news")
	if err != nil {
		t.Fatal(err)
	}

	if err := news.CheckPath(absolute); err != nil {
		t.Errorf("CheckPath(%q) = %v", absolute, err)
	}
	if news.CheckPath("news") == nil {
		t.Error("CheckPath accepted a relative path")
	}
	if news.CheckPath(filepath.Join(absolute, "ニュース")) == nil {
		t.Error("CheckPath accepted a path that is not ASCII")
	}
}

func TestSchedule_Showings_AreTheRunsUntilTheNextDayTurn(t *testing.T) {
	day := time.Date(2027, 4, 1, 8, 0, 0, 0, time.Local)
	daily := calendar.Span{Start: day.Add(2 * time.Hour), End: day.Add(4 * time.Hour), Every: calendar.Every{Days: 1}}
	later := calendar.Span{Start: day.AddDate(0, 0, 3), End: day.AddDate(0, 0, 4)}
	schedule := news.Schedule{{Name: "daily", When: daily}, {Name: "later", When: later}}

	showings := schedule.Showings(day.Add(time.Hour))

	if len(showings) != 1 || showings[0].Picture.Name != "daily" || !showings[0].Start.Equal(daily.Start) || !showings[0].End.Equal(daily.End) {
		t.Fatalf("Showings() = %+v", showings)
	}
}

func TestSchedule_Picture_FindsByName(t *testing.T) {
	schedule := news.Schedule{{Name: "a"}, {Name: "b"}}

	picture, err := schedule.Picture("b")
	_, errUnknown := schedule.Picture("c")

	if err != nil || picture != &schedule[1] || errUnknown != news.ErrUnknown {
		t.Fatalf("Picture() = %p, %v; unknown: %v", picture, err, errUnknown)
	}
}
