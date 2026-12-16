package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/dhowden/tag"
)

func main() {
	i := flag.String("in", "", "Input directory")
	o := flag.String("out", "", "Output directory")
	a := flag.String("artist", "", "Artist to use when the artist tag is missing")
	d := flag.Bool("dry-run", false, "Show what would be done without moving files")
	flag.Parse()

	if *i == "" {
		log.Fatal("Input directory not set")
	}
	if *o == "" {
		log.Fatal("Output directory not set")
	}

	if err := iterate(*i, *o, *a, *d); err != nil {
		log.Fatal(err)
	}
}

func iterate(input, output, artist string, dryRun ...bool) error {
	dry := len(dryRun) > 0 && dryRun[0]
	root, err := filepath.Abs(input)
	if err != nil {
		return err
	}
	outDir, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	inside := outDir == root || strings.HasPrefix(outDir, root+string(filepath.Separator))

	var failed []string
	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			// Skip the output directory (and contents) when it lives under input,
			// to avoid reprocessing already-moved files.
			if inside && (path == outDir || strings.HasPrefix(path, outDir+string(filepath.Separator))) {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".mp3", ".mp4", ".m4b":
			if err := processFile(path, outDir, artist, dry); err != nil {
				var missing *missingTagsError
				switch {
				case errors.As(err, &missing):
					log.Printf("notice: cannot process %s: missing tags: %s; derived: %s; leaving it in place", path, strings.Join(missing.tags, ", "), missing.derived())
					// A file without any tags is not a failure: leave it in place
					// and continue with the next item.
					if !missing.noTags {
						failed = append(failed, path)
					}
				default:
					log.Printf("skipping %s: %v", path, err)
					failed = append(failed, path)
				}
				return nil
			}
			if !dry {
				removeEmptyParents(filepath.Dir(path), root, outDir)
			}
		}
		return nil
	})
	if walkErr != nil {
		return walkErr
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d file(s) could not be processed", len(failed))
	}
	return nil
}

// removeEmptyParents removes dir and any empty parent directories up to (but
// not including) root. It stops at the first non-empty directory. Directories
// inside outputDir are never removed.
func removeEmptyParents(dir, root, outputDir string) {
	for {
		if dir == root || dir == "." || dir == string(filepath.Separator) {
			return
		}
		if within(dir, outputDir) {
			return
		}
		if !within(dir, root) {
			return
		}
		if err := os.Remove(dir); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// within reports whether path is base itself or nested under base.
func within(path, base string) bool {
	return path == base || strings.HasPrefix(path, base+string(filepath.Separator))
}

// missingTagsError reports a file whose metadata is missing one or more of the
// tags required to organize it, along with the values derived from the folder,
// file name and -artist flag for those tags.
type missingTagsError struct {
	file                 string
	tags                 []string
	artist, album, title string
	noTags               bool
}

func (e *missingTagsError) Error() string {
	return fmt.Sprintf("%s: missing tags: %s; derived: %s", e.file, strings.Join(e.tags, ", "), e.derived())
}

// derived returns the derived artist, album and title values for the file.
func (e *missingTagsError) derived() string {
	return formatDerived(e.artist, e.album, e.title)
}

func formatDerived(artist, album, title string) string {
	return fmt.Sprintf("artist=%q, album=%q, title=%q", artist, album, title)
}

// missingTags returns the names of the required tags that are absent from m.
// A nil m means no metadata was found at all, so every tag is missing.
func missingTags(m tag.Metadata) []string {
	if m == nil {
		return []string{"artist", "album", "title"}
	}
	return missingTagNames(m.Artist(), m.Album(), m.Title())
}

// missingTagNames returns the names of the required tags that are empty.
func missingTagNames(artist, album, title string) []string {
	var missing []string
	if artist == "" {
		missing = append(missing, "artist")
	}
	if album == "" {
		missing = append(missing, "album")
	}
	if title == "" {
		missing = append(missing, "title")
	}
	return missing
}

// bracketPattern matches bracketed sections such as "[Official Video]" that are
// commonly appended to folder and file names but are not part of the real title.
var bracketPattern = regexp.MustCompile(`\[[^\]]*\]`)

// cleanName removes bracketed sections from a folder or file name and collapses
// the remaining whitespace.
func cleanName(name string) string {
	name = bracketPattern.ReplaceAllString(name, " ")
	return strings.Join(strings.Fields(name), " ")
}

func sanitize(s string) string {
	s = strings.ReplaceAll(s, ":", "")
	s = strings.ReplaceAll(s, "/", "")
	s = strings.ReplaceAll(s, "\\", "")
	s = strings.ReplaceAll(s, "\x00", "")
	return strings.TrimSpace(s)
}

// deriveTags fills empty tag values from the given fallbacks: the artist from
// the -artist flag, the album from the containing folder name, and the title
// from the file name. The results are sanitized for use in paths.
func deriveTags(f, artistFallback, artist, album, title string) (string, string, string) {
	if artist == "" {
		artist = artistFallback
	}
	if album == "" {
		album = cleanName(filepath.Base(filepath.Dir(f)))
	}
	if title == "" {
		title = cleanName(strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)))
	}
	return sanitize(artist), sanitize(album), sanitize(title)
}

func processFile(f, outputDir, artistFallback string, dryRun ...bool) error {
	dry := len(dryRun) > 0 && dryRun[0]
	if dry {
		fmt.Println("Dry run: processing " + f)
	} else {
		fmt.Println("Processing " + f)
	}
	file, err := os.Open(f)
	if err != nil {
		return err
	}

	m, err := tag.ReadFrom(file)
	file.Close()
	noTags := errors.Is(err, tag.ErrNoTagsFound)
	if err != nil && !noTags {
		return err
	}

	var artist, album, title string
	if m != nil {
		artist = m.Artist()
		album = m.Album()
		title = m.Title()
	}

	artist, album, title = deriveTags(f, artistFallback, artist, album, title)

	if missing := missingTagNames(artist, album, title); len(missing) > 0 {
		return &missingTagsError{file: f, tags: missing, artist: artist, album: album, title: title, noTags: noTags}
	}

	titleDir := filepath.Join(outputDir, artist, album, title)
	destName := title + filepath.Ext(f)
	if srcDir := filepath.Dir(f); srcDir == titleDir || isNumberedDir(srcDir, titleDir) {
		// The file already lives in the title directory (or one of its numbered
		// variants): only rename it in place so it carries the title name.
		dest := filepath.Join(srcDir, destName)
		if f == dest {
			return nil
		}
		dest = uniquePath(dest)
		if dry {
			fmt.Printf("Would rename %s to %s\n", f, dest)
			return nil
		}
		return moveFile(f, dest)
	}
	destDir := uniqueDir(titleDir)
	dest := filepath.Join(destDir, destName)
	if dry {
		fmt.Printf("Would move %s to %s\n", f, dest)
		return nil
	}
	if err := os.MkdirAll(destDir, 0777); err != nil {
		return err
	}
	return moveFile(f, dest)
}

// moveFile renames src to dst, falling back to copy+delete when the rename
// fails across filesystems (EXDEV).
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err != nil {
		return copyFile(src, dst)
	}
	return nil
}

// uniqueDir returns a non-colliding directory path by appending " - n" when
// the directory already exists. The first collision becomes "dir - 2", then
// "dir - 3", and so on.
func uniqueDir(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s - %d", p, i)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

// uniquePath returns a non-colliding file path by appending " - n" before the
// extension when a file already exists at the given path. The first collision
// becomes " - 2", then " - 3", and so on.
func uniquePath(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s - %d%s", base, i, ext)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

// isNumberedDir reports whether dir is a numbered variant ("base - 2",
// "base - 3", ...) of base.
func isNumberedDir(dir, base string) bool {
	if filepath.Dir(dir) != filepath.Dir(base) {
		return false
	}
	name := filepath.Base(dir)
	prefix := filepath.Base(base) + " - "
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(name, prefix))
	return err == nil && n >= 2
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Remove(src)
}
