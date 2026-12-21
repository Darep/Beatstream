package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tommyo123/mtag"
	"github.com/tommyo123/mtag/ape"
	"github.com/tommyo123/mtag/id3v2"
)

func TestNewSongFromFileMetadata(t *testing.T) {
	tests := []struct {
		name      string
		file      string
		extension string
		duration  int
		disc      int
	}{
		{"MP3", "tagged.mp3", "mp3", 3, 0},
		{"VBR MP3 without Xing", "tagged-vbr-no-xing.mp3", "mp3", 10, 0},
		{"Ogg", "tagged.ogg", "ogg", 3, 0},
		{"FLAC", "tagged.flac", "flac", 3, 0},
		{"M4A", "tagged.m4a", "m4a", 3, 0},
		{"raw AAC", "tagged.aac", "aac", 3, 2},
		{"WAV with RIFF metadata", "tagged.wav", "wav", 3, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			song, err := newSongFromFile(filepath.Join("testdata", "metadata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			if song == nil {
				t.Fatal("newSongFromFile returned no song")
			}

			if song.Extension != tt.extension {
				t.Errorf("extension = %q, want %q", song.Extension, tt.extension)
			}
			if song.Title != "Fixture Title" {
				t.Errorf("title = %q, want %q", song.Title, "Fixture Title")
			}
			if song.Artist != "Fixture Artist" {
				t.Errorf("artist = %q, want %q", song.Artist, "Fixture Artist")
			}
			if song.Album != "Fixture Album" {
				t.Errorf("album = %q, want %q", song.Album, "Fixture Album")
			}
			if song.TrackNum == nil || *song.TrackNum != 7 {
				t.Errorf("track number = %v, want 7", song.TrackNum)
			}
			if tt.disc == 0 && song.DiscNum != nil || tt.disc > 0 && (song.DiscNum == nil || *song.DiscNum != tt.disc) {
				t.Errorf("disc number = %v, want %d", song.DiscNum, tt.disc)
			}
			if song.Length != tt.duration {
				t.Errorf("duration = %d, want %d", song.Length, tt.duration)
			}
		})
	}
}

func TestNewSongFromFileWithTrailingData(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "metadata", "tagged-vbr-no-xing.mp3"))
	if err != nil {
		t.Fatal(err)
	}

	tag := ape.New()
	tag.Set(ape.FieldComment, "trailing tag")
	encoded, err := tag.Encode()
	if err != nil {
		t.Fatal(err)
	}
	for name, trailing := range map[string][]byte{
		"APEv2":        encoded,
		"zero padding": make([]byte, 512),
		"junk":         []byte("non-audio trailing bytes"),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tagged-vbr-no-xing.mp3")
			if err := os.WriteFile(path, append(data, trailing...), 0o600); err != nil {
				t.Fatal(err)
			}

			song, err := newSongFromFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if song == nil || song.Length != 10 {
				t.Fatalf("song = %#v, want a 10-second song", song)
			}
		})
	}
}

func TestNewSongFromFileWithMultipleValues(t *testing.T) {
	for _, tt := range []struct {
		name string
		file string
		set  func(*mtag.File)
	}{
		{"Vorbis", "tagged.flac", func(file *mtag.File) {
			for _, field := range []string{"TITLE", "ARTIST", "ALBUM"} {
				file.SetCustomValues(field, "First", "", "Second", "")
			}
		}},
		{"ID3v2", "tagged.mp3", func(file *mtag.File) {
			for _, frame := range []string{id3v2.FrameTitle, id3v2.FrameArtist, id3v2.FrameAlbum} {
				file.ID3v2().SetText(frame, "First", "", "Second", "", "")
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.file)
			data, err := os.ReadFile(filepath.Join("testdata", "metadata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}

			file, err := mtag.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			tt.set(file)
			if err := file.Save(); err != nil {
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}

			song, err := newSongFromFile(path)
			if err != nil {
				t.Fatal(err)
			}
			const want = "First / Second"
			if song == nil || song.Title != want || song.Artist != want || song.Album != want {
				t.Fatalf("song = %#v, want title, artist, and album %q", song, want)
			}
		})
	}
}

func TestNewSongFromFileWithSingleNULUTF16Text(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "metadata", "tagged.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	audio := data[10+(int(data[6])<<21|int(data[7])<<14|int(data[8])<<7|int(data[9])):]

	// ID3v2.4 TIT2 in UTF-16 with BOM, ended by one NUL byte instead of two, as some taggers write it.
	body := []byte{0x01, 0xFF, 0xFE, 'O', 0, 'v', 0, 'i', 0, 0}
	frame := append([]byte{'T', 'I', 'T', '2', 0, 0, 0, byte(len(body)), 0, 0}, body...)
	tag := append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, byte(len(frame))}, frame...)
	path := filepath.Join(t.TempDir(), "single-nul.mp3")
	if err := os.WriteFile(path, append(tag, audio...), 0o600); err != nil {
		t.Fatal(err)
	}

	song, err := newSongFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if song == nil || song.Title != "Ovi" {
		t.Fatalf("song = %#v, want title %q", song, "Ovi")
	}
}

func TestNewSongFromFileWithQuietAACIntro(t *testing.T) {
	// 44.1 kHz stereo ADTS frames: tiny ones for silence, then full-size audio.
	frames := func(size, count int) []byte {
		frame := make([]byte, size)
		copy(frame, []byte{0xFF, 0xF1, 0x50, 0x80, byte(size >> 3), byte(size<<5) | 0x1F, 0xFC})
		return bytes.Repeat(frame, count)
	}
	path := filepath.Join(t.TempDir(), "quiet-intro.aac")
	if err := os.WriteFile(path, append(frames(16, 200), frames(400, 800)...), 0o600); err != nil {
		t.Fatal(err)
	}

	song, err := newSongFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if song == nil || song.Length != 23 { // 1000 frames * 1024 samples / 44100 Hz
		t.Fatalf("song = %#v, want a 23-second song", song)
	}
}
