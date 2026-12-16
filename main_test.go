package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dhowden/tag"
)

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		"":                     "",
		"Artist":               "Artist",
		"Artist: Live":         "Artist Live",
		"Rock: Roll: Best of:": "Rock Roll Best of",
		"with: colons: inside": "with colons inside",
		"no-colons-here":       "no-colons-here",
		"multiple::double":     "multipledouble",
		":leading":             "leading",
		"trailing:":            "trailing",
		"a/b/c":                "abc",
		`..\..\evil`:           "....evil",
		" spaced ":             "spaced",
	}
	for in, want := range cases {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMissingTags(t *testing.T) {
	tests := []struct {
		name string
		m    tag.Metadata
		want []string
	}{
		{"nil metadata", nil, []string{"artist", "album", "title"}},
	}
	for _, tt := range tests {
		got := missingTags(tt.m)
		if len(got) != len(tt.want) {
			t.Fatalf("%s: missingTags = %v, want %v", tt.name, got, tt.want)
		}
		for i := range tt.want {
			if got[i] != tt.want[i] {
				t.Errorf("%s: missingTags = %v, want %v", tt.name, got, tt.want)
			}
		}
	}
}

func TestProcessFileCreatesTaggedDirectories(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	src := filepath.Join(inputDir, "input.mp3")
	if err := os.WriteFile(src, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("writing source file: %v", err)
	}

	if err := processFile(src, outputDir, ""); err != nil {
		t.Fatalf("processFile: %v", err)
	}

	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("expected source file to be moved (renamed), still exists: %v", err)
	}

	expected := filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title", "Test Title.mp3")
	if _, err := os.Stat(expected); err != nil {
		t.Errorf("expected moved file at %q, got error: %v", expected, err)
	}
}

func TestProcessFileDryRunDoesNotMoveOrCreate(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	src := filepath.Join(inputDir, "input.mp3")
	if err := os.WriteFile(src, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("writing source file: %v", err)
	}

	if err := processFile(src, outputDir, "", true); err != nil {
		t.Fatalf("processFile dry run: %v", err)
	}

	if _, err := os.Stat(src); err != nil {
		t.Errorf("source file should remain in dry run: %v", err)
	}
	dest := filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title", "Test Title.mp3")
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("destination should not exist in dry run: %v", err)
	}
}

func TestIterateDryRunKeepsEmptyParentFolder(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	item := filepath.Join(inputDir, "album-item")
	if err := os.MkdirAll(item, 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(item, "track.mp3")
	if err := os.WriteFile(src, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("write track: %v", err)
	}

	if err := iterate(inputDir, outputDir, "", true); err != nil {
		t.Fatalf("iterate dry run: %v", err)
	}

	if _, err := os.Stat(item); err != nil {
		t.Errorf("input folder should be kept in dry run: %v", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Errorf("source file should be kept in dry run: %v", err)
	}
	if _, err := os.Stat(outputDir); err != nil {
		t.Errorf("output dir should remain untouched: %v", err)
	}
}

func TestProcessFileAlreadyAtDestination(t *testing.T) {
	outputDir := t.TempDir()
	dest := filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title")
	if err := os.MkdirAll(dest, 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(dest, "Test Title.mp3")
	if err := os.WriteFile(src, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("writing source file: %v", err)
	}

	if err := processFile(src, outputDir, ""); err != nil {
		t.Fatalf("processFile: %v", err)
	}

	if _, err := os.Stat(src); err != nil {
		t.Errorf("expected file to remain at %q after rename to itself, got error: %v", src, err)
	}
}

func TestProcessFileAlreadyAtDestinationRelativeOutput(t *testing.T) {
	base := t.TempDir()
	// Chdir so a relative output path is meaningful.
	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(base); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer os.Chdir(oldwd)

	if err := os.MkdirAll(filepath.Join("library", "Test Artist", "Test Album", "Test Title"), 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join("library", "Test Artist", "Test Album", "Test Title", "Test Title.mp3")
	if err := os.WriteFile(src, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := processFile(src, "library", ""); err != nil {
		t.Fatalf("processFile: %v", err)
	}

	if _, err := os.Stat(src); err != nil {
		t.Errorf("file should remain at destination, not duplicated: %v", err)
	}
	if _, err := os.Stat(filepath.Join("library", "Test Artist", "Test Album", "Test Title - 2")); !os.IsNotExist(err) {
		t.Error("file was needlessly duplicated despite being at destination")
	}
}

func TestProcessFileMissingInput(t *testing.T) {
	if err := processFile("/does/not/exist.mp3", t.TempDir(), ""); err == nil {
		t.Error("expected error for missing input file, got nil")
	}
}

func TestProcessFileMissingMetadata(t *testing.T) {
	src := filepath.Join(t.TempDir(), "x.mp3")
	if err := os.WriteFile(src, makeEmptyTag(), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := processFile(src, t.TempDir(), ""); err == nil {
		t.Error("expected error for missing metadata, got nil")
	}
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"Album":                       "Album",
		"Album [Deluxe]":              "Album",
		"Track [Official Video] [HD]": "Track",
		"  spaced  [x]  name ":        "spaced name",
		"[Only Brackets]":             "",
		"Name[no space]WithBrackets":  "Name WithBrackets",
	}
	for in, want := range cases {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProcessFileDerivesMissingTagsFromNames(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	albumDir := filepath.Join(inputDir, "Folder Album [Deluxe]")
	if err := os.MkdirAll(albumDir, 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(albumDir, "File Title [Official Video].mp3")
	if err := os.WriteFile(src, makeTag("Test Artist", "", ""), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := processFile(src, outputDir, ""); err != nil {
		t.Fatalf("processFile: %v", err)
	}

	expected := filepath.Join(outputDir, "Test Artist", "Folder Album", "File Title", "File Title.mp3")
	if _, err := os.Stat(expected); err != nil {
		t.Errorf("expected moved file at %q, got error: %v", expected, err)
	}
}

func TestProcessFileUsesArtistFallback(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	src := filepath.Join(inputDir, "ignored.mp3")
	if err := os.WriteFile(src, makeTag("", "Tag Album", "Tag Title"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := processFile(src, outputDir, "Fallback Artist"); err != nil {
		t.Fatalf("processFile: %v", err)
	}

	expected := filepath.Join(outputDir, "Fallback Artist", "Tag Album", "Tag Title", "Tag Title.mp3")
	if _, err := os.Stat(expected); err != nil {
		t.Errorf("expected moved file at %q, got error: %v", expected, err)
	}
}

func TestProcessFileMissingArtistWithoutFallback(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "track.mp3")
	if err := os.WriteFile(src, makeTag("", "Tag Album", "Tag Title"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	err := processFile(src, t.TempDir(), "")
	var missing *missingTagsError
	if !errors.As(err, &missing) {
		t.Fatalf("expected missingTagsError, got %v", err)
	}
	if len(missing.tags) != 1 || missing.tags[0] != "artist" {
		t.Errorf("missing tags = %v, want [artist]", missing.tags)
	}
	if missing.artist != "" {
		t.Errorf("derived artist = %q, want empty", missing.artist)
	}
	if missing.album != "Tag Album" {
		t.Errorf("derived album = %q, want %q", missing.album, "Tag Album")
	}
	if missing.title != "Tag Title" {
		t.Errorf("derived title = %q, want %q", missing.title, "Tag Title")
	}
}

func TestDeriveTags(t *testing.T) {
	src := filepath.Join("music", "Folder Album [Deluxe]", "File Title [Official Video].mp3")
	tests := []struct {
		name                             string
		fallback, artist, album, title   string
		wantArtist, wantAlbum, wantTitle string
	}{
		{"all from folder/file/flag", "Flag Artist", "", "", "", "Flag Artist", "Folder Album", "File Title"},
		{"existing tags kept", "", "A", "B", "C", "A", "B", "C"},
		{"sanitized", "Flag: Artist", "", "", "", "Flag Artist", "Folder Album", "File Title"},
	}
	for _, tt := range tests {
		artist, album, title := deriveTags(src, tt.fallback, tt.artist, tt.album, tt.title)
		if artist != tt.wantArtist || album != tt.wantAlbum || title != tt.wantTitle {
			t.Errorf("%s: deriveTags = (%q, %q, %q), want (%q, %q, %q)", tt.name, artist, album, title, tt.wantArtist, tt.wantAlbum, tt.wantTitle)
		}
	}
}

func TestMissingTagsErrorReportsDerivedValues(t *testing.T) {
	src := filepath.Join("music", "track.mp3")
	err := &missingTagsError{file: src, tags: []string{"artist"}, artist: "", album: "Tag Album", title: "Tag Title"}
	want := `artist="", album="Tag Album", title="Tag Title"`
	if got := err.derived(); got != want {
		t.Errorf("derived() = %q, want %q", got, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("Error() = %q, should contain %q", err.Error(), want)
	}
}

func TestCopyFile(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src.bin")
	dst := filepath.Join(t.TempDir(), "dst.bin")
	data := []byte("hello world copy")
	if err := os.WriteFile(src, data, 0644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	if err := copyFile(src, dst); err != nil {
		t.Fatalf("copyFile: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if string(got) != string(data) {
		t.Errorf("copy mismatch: got %q want %q", got, data)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("source should be removed after copy, err=%v", err)
	}
}

func TestIterateContinuesPastFailedFile(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	// A good file that should be moved.
	good := filepath.Join(inputDir, "good.mp3")
	if err := os.WriteFile(good, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("write good: %v", err)
	}
	// A bad file (missing metadata) that should be skipped without aborting.
	bad := filepath.Join(inputDir, "bad.mp3")
	if err := os.WriteFile(bad, makeEmptyTag(), 0644); err != nil {
		t.Fatalf("write bad: %v", err)
	}

	// iterate should process the good file and report the failed one at the end.
	if err := iterate(inputDir, outputDir, ""); err == nil {
		t.Error("expected error reporting failed file, got nil")
	}

	if _, err := os.Stat(filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title", "Test Title.mp3")); err != nil {
		t.Errorf("good file should have been moved despite the bad one: %v", err)
	}
	if _, err := os.Stat(bad); err != nil {
		t.Errorf("bad file should have been left in place, got error: %v", err)
	}
}

func TestIterateSkipsFileWithoutTags(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	// A supported extension with no recognizable tag at all.
	untagged := filepath.Join(inputDir, "untagged.mp3")
	if err := os.WriteFile(untagged, bytes.Repeat([]byte("x"), 256), 0644); err != nil {
		t.Fatalf("write untagged: %v", err)
	}
	// A good file that should still be moved.
	good := filepath.Join(inputDir, "good.mp3")
	if err := os.WriteFile(good, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("write good: %v", err)
	}

	if err := iterate(inputDir, outputDir, ""); err != nil {
		t.Fatalf("iterate should not fail on a file without tags: %v", err)
	}

	if _, err := os.Stat(untagged); err != nil {
		t.Errorf("untagged file should have been left in place: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title", "Test Title.mp3")); err != nil {
		t.Errorf("good file should have been moved: %v", err)
	}
}

func TestIterateDerivesTagsForFilesWithoutTags(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	albumDir := filepath.Join(inputDir, "Folder Album [Deluxe]")
	if err := os.MkdirAll(albumDir, 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// A supported extension with no recognizable tag at all.
	untagged := filepath.Join(albumDir, "File Title [Official Video].mp3")
	if err := os.WriteFile(untagged, bytes.Repeat([]byte("x"), 256), 0644); err != nil {
		t.Fatalf("write untagged: %v", err)
	}

	// With an artist fallback, every missing tag can be derived, so the file
	// should be moved instead of being left in place.
	if err := iterate(inputDir, outputDir, "Fallback Artist"); err != nil {
		t.Fatalf("iterate: %v", err)
	}

	want := filepath.Join(outputDir, "Fallback Artist", "Folder Album", "File Title", "File Title.mp3")
	if _, err := os.Stat(want); err != nil {
		t.Errorf("expected moved file at %q: %v", want, err)
	}
	if _, err := os.Stat(untagged); !os.IsNotExist(err) {
		t.Errorf("untagged file should have been moved: %v", err)
	}
}

func TestIterateRemovesEmptyItemFolder(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	item := filepath.Join(inputDir, "album-item")
	if err := os.MkdirAll(item, 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(item, "track.mp3"), makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("write track: %v", err)
	}

	if err := iterate(inputDir, outputDir, ""); err != nil {
		t.Fatalf("iterate: %v", err)
	}

	if _, err := os.Stat(item); !os.IsNotExist(err) {
		t.Errorf("empty item folder should have been removed, stat err=%v", err)
	}
	if _, err := os.Stat(inputDir); err != nil {
		t.Errorf("input root should be kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title", "Test Title.mp3")); err != nil {
		t.Errorf("track should have been moved: %v", err)
	}
}

func TestUniqueDir(t *testing.T) {
	dir := t.TempDir()

	a := filepath.Join(dir, "a")
	if got := uniqueDir(a); got != a {
		t.Errorf("uniqueDir on missing dir = %q, want %q", got, a)
	}
	if err := os.MkdirAll(a, 0777); err != nil {
		t.Fatalf("mkdir a: %v", err)
	}

	b := uniqueDir(a)
	wantB := filepath.Join(dir, "a - 2")
	if b != wantB {
		t.Errorf("uniqueDir after collision = %q, want %q", b, wantB)
	}
	if err := os.MkdirAll(b, 0777); err != nil {
		t.Fatalf("mkdir b: %v", err)
	}

	c := uniqueDir(a)
	wantC := filepath.Join(dir, "a - 3")
	if c != wantC {
		t.Errorf("uniqueDir after second collision = %q, want %q", c, wantC)
	}
}

func TestProcessFileRenamesTitleDirOnCollision(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	src1 := filepath.Join(inputDir, "one", "track1.m4b")
	if err := os.MkdirAll(filepath.Dir(src1), 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(src1, makeTag("Test Artist", "Test Album", "a"), 0644); err != nil {
		t.Fatalf("write src1: %v", err)
	}
	if err := processFile(src1, outputDir, ""); err != nil {
		t.Fatalf("processFile src1: %v", err)
	}

	src2 := filepath.Join(inputDir, "two", "track2.m4b")
	if err := os.MkdirAll(filepath.Dir(src2), 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(src2, makeTag("Test Artist", "Test Album", "a"), 0644); err != nil {
		t.Fatalf("write src2: %v", err)
	}
	if err := processFile(src2, outputDir, ""); err != nil {
		t.Fatalf("processFile src2: %v", err)
	}

	first := filepath.Join(outputDir, "Test Artist", "Test Album", "a", "a.m4b")
	if _, err := os.Stat(first); err != nil {
		t.Errorf("first file should be at %q: %v", first, err)
	}
	second := filepath.Join(outputDir, "Test Artist", "Test Album", "a - 2", "a.m4b")
	if _, err := os.Stat(second); err != nil {
		t.Errorf("second file should be at %q: %v", second, err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Test Artist", "Test Album", "a - 2", "a")); !os.IsNotExist(err) {
		t.Errorf("title directory should not be nested inside its numbered variant: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Test Artist", "Test Album", "a - 2", "track2.m4b")); !os.IsNotExist(err) {
		t.Errorf("second file should have been renamed to the title: %v", err)
	}
}

func TestProcessFileRenamesInPlaceInsideTitleDir(t *testing.T) {
	outputDir := t.TempDir()
	titleDir := filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title")
	if err := os.MkdirAll(titleDir, 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	src := filepath.Join(titleDir, "old-name.m4b")
	if err := os.WriteFile(src, makeTag("Test Artist", "Test Album", "Test Title"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := processFile(src, outputDir, ""); err != nil {
		t.Fatalf("processFile: %v", err)
	}

	want := filepath.Join(titleDir, "Test Title.m4b")
	if _, err := os.Stat(want); err != nil {
		t.Errorf("expected renamed file at %q: %v", want, err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("old file name should be gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title - 2")); !os.IsNotExist(err) {
		t.Errorf("renaming in place should not create a numbered directory: %v", err)
	}
}
func TestIterateSkipsDirectoriesAndUnsupportedExtensions(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := t.TempDir()

	sub := filepath.Join(inputDir, "subdir")
	if err := os.MkdirAll(sub, 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Unsupported extension should not be moved.
	txt := filepath.Join(inputDir, "notes.txt")
	if err := os.WriteFile(txt, []byte("hello"), 0644); err != nil {
		t.Fatalf("writing txt: %v", err)
	}
	// Supported extension should be moved.
	mp3 := filepath.Join(inputDir, "move.mp3")
	if err := os.WriteFile(mp3, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("writing mp3: %v", err)
	}

	if err := iterate(inputDir, outputDir, ""); err != nil {
		t.Fatalf("iterate: %v", err)
	}

	if _, err := os.Stat(txt); err != nil {
		t.Errorf("txt file should not have been moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outputDir, "Test Artist", "Test Album", "Test Title", "Test Title.mp3")); err != nil {
		t.Errorf("mp3 file should have been moved: %v", err)
	}
}

func TestIterateMissingRoot(t *testing.T) {
	if err := iterate("/does/not/exist", t.TempDir(), ""); err == nil {
		t.Error("expected error for missing root, got nil")
	}
}

func TestIterateSkipsOutputDirNestedInInput(t *testing.T) {
	inputDir := t.TempDir()
	outputDir := filepath.Join(inputDir, "library")

	// A file already in the output layout must not be reprocessed.
	alreadyMoved := filepath.Join(outputDir, "Test Artist", "Test Album", "Existing.mp3")
	if err := os.MkdirAll(filepath.Dir(alreadyMoved), 0777); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(alreadyMoved, makeMP3Bytes(), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	contentBefore, _ := os.ReadFile(alreadyMoved)

	// A raw input file that should be moved into the nested output dir.
	raw := filepath.Join(inputDir, "raw.mp3")
	if err := os.WriteFile(raw, makeID3v2Title("New Title"), 0644); err != nil {
		t.Fatalf("write raw: %v", err)
	}

	if err := iterate(inputDir, outputDir, ""); err != nil {
		t.Fatalf("iterate: %v", err)
	}

	// Raw file should now sit in the nested output layout.
	want := filepath.Join(outputDir, "Test Artist", "Test Album", "New Title", "New Title.mp3")
	if _, err := os.Stat(want); err != nil {
		t.Errorf("expected moved file at %q: %v", want, err)
	}
	if _, err := os.Stat(raw); !os.IsNotExist(err) {
		t.Errorf("raw file should have been moved: %v", err)
	}

	// The pre-existing organized file must be untouched (not rewritten/duplicated).
	contentAfter, _ := os.ReadFile(alreadyMoved)
	if string(contentAfter) != string(contentBefore) {
		t.Error("pre-existing organized file was modified")
	}
}
