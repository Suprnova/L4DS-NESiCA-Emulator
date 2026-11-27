package shim

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/news"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/remote"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/wire"
)

// PictureServer is what [Pictures] asks of the server: the news pictures it shows, and their
// JPEGs.
type PictureServer interface {
	News() ([]remote.Showing, error)
	Picture(name string) ([]byte, error)
}

// Pictures gives the game the server's news pictures, as Taito's NesysService downloaded them to
// the cabinet: it keeps each picture in a folder, under its name, and names it to the game by its
// path there. A picture is fetched once; the folder may be emptied at any time.
type Pictures struct {
	server PictureServer
	dir    string
	// mu keeps two games from fetching the same picture at once.
	mu sync.Mutex
}

// NewPictures returns pictures from server, kept in dir, which must pass [news.CheckPath].
func NewPictures(server PictureServer, dir string) (*Pictures, error) {
	if err := news.CheckPath(dir); err != nil {
		return nil, fmt.Errorf("news folder: %w", err)
	}
	return &Pictures{server: server, dir: dir}, nil
}

// News returns the pictures the server shows from now until the next day turn, fetching those
// the folder lacks. A picture that cannot be fetched is left out.
func (p *Pictures) News() ([]wire.EventData, error) {
	showings, err := p.server.News()
	if err != nil {
		return nil, err
	}
	var events []wire.EventData
	for _, showing := range showings {
		path, err := p.fetch(showing.Name)
		if err != nil {
			slog.Warn("news picture not fetched", "name", showing.Name, "error", err)
			continue
		}
		events = append(events, wire.EventData{Start: showing.Start, End: showing.End, Name: path})
	}
	return events, nil
}

// fetch returns the path of the picture named name in the folder, fetching it first when the
// folder lacks it.
func (p *Pictures) fetch(name string) (string, error) {
	if !news.IsName(name) {
		return "", errors.New("not a picture's name")
	}
	path := filepath.Join(p.dir, name)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}

	data, err := p.server.Picture(name)
	if err != nil {
		return "", err
	}
	if news.NameOf(data) != name {
		return "", errors.New("the picture does not match its name")
	}
	if err := os.MkdirAll(p.dir, 0o755); err != nil {
		return "", err
	}
	if err := writeFile(path, data); err != nil {
		return "", err
	}
	slog.Info("news picture fetched", "path", path)
	return path, nil
}

// writeFile writes data to path through a temporary file beside it, so the game never reads a
// partly written picture.
func writeFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), "*.part")
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err = errors.Join(err, file.Close()); err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	return nil
}
