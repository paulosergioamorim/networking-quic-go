package uploads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/dhowden/tag"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

// Service adds files to the catalog.
type Service struct {
	catalog *songs.Service
	quota   int64
}

// NewService lets each user upload up to quota bytes of audio.
func NewService(catalog *songs.Service, quota int64) *Service {
	return &Service{catalog, quota}
}

// Upload adds f to the catalog on behalf of userID. Audio the catalog already
// holds is left as it is, and does not count against the quota. It returns
// mp3.ErrNotMP3, ErrTitleTooLong, ErrArtistTooLong or songs.ErrQuotaExceeded if it
// rejects the file.
func (s *Service) Upload(ctx context.Context, userID int64, f File) (Result, error) {
	song, err := inspect(f.Content, f.Name)
	if err != nil {
		return Result{}, fmt.Errorf("inspect %q: %w", f.Name, err)
	}
	song.UploadedBy = userID
	title, artist := strings.TrimSpace(f.Title), strings.TrimSpace(f.Artist)
	if utf8.RuneCountInString(title) > maxTitleLen {
		return Result{}, ErrTitleTooLong
	}
	if utf8.RuneCountInString(artist) > maxArtistLen {
		return Result{}, ErrArtistTooLong
	}
	if title != "" {
		song.Title = title
	}
	if artist != "" {
		song.Artist = artist
	}
	id, added, err := s.catalog.Add(ctx, song, f.Content, f.Size, songs.WithinQuota(s.quota))
	if err != nil {
		return Result{}, err
	}
	song, err = s.catalog.Get(ctx, id)
	return Result{Song: song, Added: added}, err
}

// ImportDir adds every .mp3 file directly inside dir to the catalog, with no
// uploader and no quota.
func (s *Service) ImportDir(ctx context.Context, dir string) (Report, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Report{}, fmt.Errorf("import %s: %w", dir, err)
	}
	var report Report
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".mp3") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		added, err := s.importFile(ctx, path)
		switch {
		case errors.Is(err, mp3.ErrNotMP3):
			report.Skipped = append(report.Skipped, Skip{Path: path, Err: err})
		case err != nil:
			return report, fmt.Errorf("import %s: %w", path, err)
		case added:
			report.Added++
		default:
			report.Existing++
		}
	}
	return report, nil
}

func (s *Service) importFile(ctx context.Context, path string) (added bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	song, err := inspect(f, path)
	if err != nil {
		return false, err
	}
	_, added, err = s.catalog.Add(ctx, song, f, info.Size())
	return added, err
}

// inspect describes the MP3 in f: its duration, and the title and artist of its
// tags, with the name of filename standing in for a missing title. It leaves f at
// the start. Content that is not an MP3 yields mp3.ErrNotMP3.
func inspect(f io.ReadSeeker, filename string) (songs.Song, error) {
	// The content is validated before the tags are read: the tag reader fails on
	// files shorter than an ID3v1 tag instead of reporting no tags.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return songs.Song{}, err
	}
	duration, err := mp3.Duration(f)
	if err != nil {
		return songs.Song{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return songs.Song{}, err
	}
	song := songs.Song{Mime: "audio/mpeg", Duration: duration}
	m, err := tag.ReadFrom(f)
	switch {
	case err == nil:
		song.Title, song.Artist = m.Title(), m.Artist()
	case !errors.Is(err, tag.ErrNoTagsFound):
		return songs.Song{}, fmt.Errorf("read tags: %w", err)
	}
	if song.Title == "" {
		base := filepath.Base(filename)
		song.Title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	_, err = f.Seek(0, io.SeekStart)
	return song, err
}
