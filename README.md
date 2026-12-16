# tagger

A small Go tool that organizes audio files by their metadata. It walks an input
directory and moves every supported audio file into an `Artist/Album/Title/`
layout under an output directory, using the file's embedded ID3 tags.

## Supported formats

- `.mp3`
- `.mp4`
- `.m4b`

Tags are read using [github.com/dhowden/tag](https://github.com/dhowden/tag).

## Usage

```sh
tagger -in <input directory> -out <output directory>
```

Files are moved from:

```
<input>/some/path/track.mp3
```

into:

```
<output>/<Artist>/<Album>/<Title>/<Title>.mp3
```

The file is renamed to the title (keeping its extension). If the title directory
already exists, a new one is used instead: `<Title> - 2`, `<Title> - 3`, and so
on. The renamed file sits directly inside that directory.

Colons (`:`) are stripped from Artist, Album and Title so the resulting paths
are valid on Windows filesystems.

If the album tag is missing, the name of the containing folder is used. If the
title tag is missing, the file name (without extension) is used. Bracketed
sections such as `[Official Video]` or `[FLAC]` are removed from these fallback
names. These fallbacks also apply to files that have no tags at all. If the
artist tag is missing, the value of `-artist` is used; when that flag is not set
the file is left in place.

### Example

```sh
tagger -in ~/Music/incoming -out ~/Music/library
```

## Build

```sh
make build          # produces ./tagger in the project root
make install        # installs to $(PREFIX)/bin (PREFIX defaults to /usr/local)
make test           # run unit tests
make vet            # run go vet
make clean          # remove the built binary
```

## Options

| Flag      | Description                                                    |
|-----------|----------------------------------------------------------------|
| `-in`     | Input directory (required)                                     |
| `-out`    | Output directory (required)                                    |
| `-artist` | Artist to use when the artist tag is missing                   |
| `-dry-run`| Show what would be done without moving or creating anything    |
