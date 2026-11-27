package shim_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/news"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/remote"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/shim"
)

// pictureServer shows one showing of each of its pictures, by name, and counts the fetches.
type pictureServer struct {
	pictures map[string][]byte
	fetches  int
}

func (s *pictureServer) News() ([]remote.Showing, error) {
	var showings []remote.Showing
	for name := range s.pictures {
		showings = append(showings, remote.Showing{Name: name, Start: time.Unix(1, 0), End: time.Unix(2, 0)})
	}
	return showings, nil
}

func (s *pictureServer) Picture(name string) ([]byte, error) {
	s.fetches++
	data, found := s.pictures[name]
	if !found {
		return nil, errors.New("no such picture")
	}
	return data, nil
}

func newPictures(t *testing.T, server shim.PictureServer) (*shim.Pictures, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "news")
	pictures, err := shim.NewPictures(server, dir)
	if err != nil {
		t.Fatal(err)
	}
	return pictures, dir
}

func TestPictures_News_FetchesAPictureOnceAndNamesItByItsPath(t *testing.T) {
	name := news.NameOf([]byte("jpeg"))
	server := &pictureServer{pictures: map[string][]byte{name: []byte("jpeg")}}
	pictures, dir := newPictures(t, server)

	first, err := pictures.News()
	second, errSecond := pictures.News()

	want := filepath.Join(dir, name)
	if err != nil || errSecond != nil || len(first) != 1 || first[0].Name != want || len(second) != 1 || second[0].Name != want {
		t.Fatalf("News() = %+v, %v; then %+v, %v", first, err, second, errSecond)
	}
	if data, err := os.ReadFile(want); err != nil || string(data) != "jpeg" || server.fetches != 1 {
		t.Fatalf("kept %q, %v after %d fetches", data, err, server.fetches)
	}
}

func TestPictures_News_PictureNotMatchingItsName_IsLeftOut(t *testing.T) {
	name := news.NameOf([]byte("jpeg"))
	pictures, dir := newPictures(t, &pictureServer{pictures: map[string][]byte{name: []byte("other")}})

	events, err := pictures.News()

	if _, statErr := os.Stat(filepath.Join(dir, name)); err != nil || len(events) != 0 || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("News() = %+v, %v; kept: %v", events, err, statErr)
	}
}

func TestPictures_News_NameThatIsNotAPicturesName_IsLeftOut(t *testing.T) {
	server := &pictureServer{pictures: map[string][]byte{`..\escape.jpg`: []byte("jpeg")}}
	pictures, _ := newPictures(t, server)

	events, err := pictures.News()

	if err != nil || len(events) != 0 || server.fetches != 0 {
		t.Fatalf("News() = %+v, %v after %d fetches", events, err, server.fetches)
	}
}

func TestNewPictures_RelativeFolder_IsAnError(t *testing.T) {
	_, err := shim.NewPictures(&pictureServer{}, "news")

	if err == nil {
		t.Fatal("NewPictures() error = nil")
	}
}
