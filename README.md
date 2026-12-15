# lingq_upload

## Purpose
This project automates uploading audiobooks to [LingQ](https://www.lingq.com) using the [LingQ API](https://www.lingq.com/apidocs/).

It consists of two main components:
1. **Go downloader** - Downloads books from sites like english-e-reader.net
2. **Python uploader** - Uploads books (EPUB + MP3s) to LingQ

## Local analytics storage

Initialize or upgrade the local database from the repository root with Go 1.21+
and the `sqlite3` CLI (3.38+ with JSON support) on PATH.

```bash
go run ./cmd/analytics
sqlite3 .lingq/analytics.sqlite 'PRAGMA user_version; PRAGMA integrity_check;'
go test ./internal/storage
```

Use `-db /path/to/analytics.sqlite` to choose another local file. The default
`.lingq/` directory is ignored by Git. New directories and database files use
owner-only permissions on Unix. Keep database copies and exports private.
Initialization is offline and requires no API key.

### Data and migration conventions

- Call `storage.Open(ctx, path)` and `Store.Import(ctx, batch)` from Go.
  The caller verifies ownership and supplies the account and remote IDs.
  The store passes SQL and JSON to the SQLite CLI over stdin, with foreign
  keys enabled. It saves only the fields in the schema.
- Give each observation a unique run ID per account. An identical retry is a
  no-op. A changed payload with the same ID fails. Use a new ID for a fresh
  attempt. Only `complete` batches write observations and transactions.
  A `partial` or `failed` batch records just the run. Invalid imports roll back.
- Include the parent course of each lesson in the same batch. Observations
  retain course and lesson visibility independently. Views are cumulative,
  with NULL for unknown counts. Observation times use UTC and reporting days
  use Singapore time (UTC+8). Remote dates and first observation times are
  separate. Neither establishes the original upload or approval time.
- Supply signed integer hundredths of a point, so 12.34 points is 1234.
  A repeated transaction ID with changed values fails reconciliation.
- Analytics and discovery share one migration sequence in
  `internal/storage/migrations/`. Append the next `NNN_name.sql` file and
  keep released migrations unchanged. The runner owns the transaction and
  `PRAGMA user_version`. Test upgrades with existing data.

## Quick Start

### 1. Setup Environment

Create a `.env` file in the project root:

```bash
# Get your API key from https://www.lingq.com/accounts/apikey
APIKey="Token YOUR_API_KEY_HERE"

# Language code (en for English, fr for French, etc.)
postAddress="https://www.lingq.com/api/v2/en/lessons/"

# Status: "shared" for public, "private" for copyrighted material
status="shared"
```

### 2. Download a Book (Go)

```bash
# Download from english-e-reader.net
go run ./cmd/download_book -book plastic-louise-spilsbury -out ./downloads

# Or use full URL
go run ./cmd/download_book -book https://english-e-reader.net/book/plastic-louise-spilsbury -out ./downloads
```

This creates a directory with:
```
downloads/plastic-louise-spilsbury/
├── metadata.json          # Book info (title, level, tags, description)
├── plastic-louise-spilsbury.epub
├── plastic-louise-spilsbury.mp3     # Unsplit audiobook
├── plastic-louise-spilsbury.cue     # Chapter markers
├── plastic-louise-spilsbury_splitted/  # Auto-split by Go downloader (if m4b-tool installed)
│   ├── Chapter_01.mp3
│   ├── Chapter_02.mp3
│   └── ...
└── cover.jpg
```

**Note:** If `m4b-tool` is installed, the Go downloader automatically detects and splits unsplit audiobooks (single MP3 > 70MB + CUE file) into individual chapter files.

### 3. Upload to LingQ (Python)

**Simple usage** (one directory with everything):
```bash
python3 upload_book.py downloads/plastic-louise-spilsbury
```

**With verbose logging**:
```bash
python3 upload_book.py downloads/plastic-louise-spilsbury -v
```

**Override metadata**:
```bash
python3 upload_book.py my-book --title "Custom Title" --level "Advanced 1" -v
```

**Alternative syntax**:
```bash
python3 upload_book.py -d downloads/my-book -v
```

## Directory Structure

The uploader supports two directory formats:

### Format 1: Flat structure (Go downloader output)
```
book-name/
├── metadata.json
├── book-name.epub
├── cover.jpg
├── Chapter_01.mp3
├── Chapter_02.mp3
└── ...
```

### Format 2: Legacy format with _splitted subdirectory
```
book-name/
├── metadata.json
├── book-name.epub
└── book-name_splitted/
    ├── cover.jpg
    ├── Chapter_01.mp3
    ├── Chapter_02.mp3
    └── ...
```

Both formats are automatically detected.

## Requirements

**System:**
- Go 1.21+ (for downloader)
- Python 3.9+ (for uploader)
- **m4b-tool** - Audio splitting (optional but recommended)
- **Calibre (ebook-convert)** - EPUB chapter splitting (required)

**Installing required tools:**
```bash
# macOS (Homebrew)
brew install m4b-tool calibre

# Ubuntu/Debian
sudo apt-get install calibre
# For m4b-tool, see: https://github.com/sandreas/m4b-tool

# NixOS/Nix
nix-env -iA nixpkgs.m4b-tool nixpkgs.calibre

# Verify installation
m4b-tool --version
ebook-convert --version
```

**Directory must contain:**
- ✅ `metadata.json` (required) - Book metadata
- ✅ `*.epub` file (required) - Book text
- ✅ Multiple `*.mp3` files (required) - Chapter audio (one per chapter)
- ✅ `cover.jpg` or `cover.png` (optional) - Will extract from EPUB if missing

**Note:** The Go downloader automatically:
- Splits unsplit audiobooks (single MP3 + CUE) using m4b-tool
- Splits single-file EPUBs into proper chapters using ebook-convert

## Command Reference

### Upload Book

```bash
# Basic usage
python3 upload_book.py <directory>

# Options
python3 upload_book.py <directory> [options]

  -d, --dir DIRECTORY        Alternative to positional directory argument
  --title TITLE              Override title from metadata.json
  --level LEVEL              Override level (Beginner 1/2, Intermediate 1/2, Advanced 1/2)
  --tags TAGS                Override tags (comma-separated)
  -v, --verbose              Enable verbose debug logging
  -h, --help                 Show help message

# Examples
python3 upload_book.py downloads/my-book
python3 upload_book.py downloads/my-book -v
python3 upload_book.py downloads/my-book --title "Custom Title" --level "Advanced 1"
python3 upload_book.py -d downloads/my-book --tags "fiction,classic,novel" -v
```

### Download Book (Go)

```bash
# Download book
go run ./cmd/download_book -book <slug-or-url> -out <directory>

# Options
  -book, -b <value>          Book slug, /book/<slug>, or full URL (required)
  -out <directory>           Output directory (default: ./downloads)
  -skip-unzip                Skip extracting MP3 zip archive

# Examples
go run ./cmd/download_book -book plastic-louise-spilsbury -out ./downloads
go run ./cmd/download_book -book /book/body-on-the-rocks-denise-kirby -out ./downloads
go run ./cmd/download_book -book https://english-e-reader.net/book/the-goldbug-edgar-allan-poe -out ./books
```

## metadata.json Format

```json
{
    "title": "Book Title - Author Name - English-e-reader",
    "level": "Beginner 1",
    "author": "Author Name",
    "description": "Book description...",
    "tags": ["tag1", "tag2", "tag3"]
}
```

**Levels:** `Beginner 1`, `Beginner 2`, `Intermediate 1`, `Intermediate 2`, `Advanced 1`, `Advanced 2`

**Tags:** Maximum 9 tags (script adds "book" tag automatically = 10 total max)

## Troubleshooting

**"ebook-convert: command not found"**
- Install Calibre: `brew install calibre` (macOS) or `sudo apt-get install calibre` (Ubuntu)
- Verify: `which ebook-convert`
- The Go downloader requires ebook-convert to split EPUB chapters

**"m4b-tool: command not found"**
- Install m4b-tool: `brew install m4b-tool` (macOS)
- Verify: `m4b-tool --version`
- Required for automatic audio splitting

**"metadata.json not found"**
- Ensure your directory contains `metadata.json`
- Use the Go downloader to automatically generate it

**"No MP3 files found"**
- Check that you have multiple MP3 files (one per chapter)
- If you downloaded manually and have a single large MP3 + CUE file:
  - Re-download using the Go downloader (it auto-splits if `m4b-tool` is installed)
  - Or split manually: `m4b-tool split --audio-format mp3 --audio-bitrate 96k --audio-channels 1 --audio-samplerate 22050 audiobook.mp3`

**"Chapter count must match MP3 count"**
- The EPUB must have the same number of chapters as MP3 files
- The Go downloader automatically processes EPUBs to match chapter structure
- If you see this error, try re-downloading with the Go downloader

**"WARNING: Detected CUE file with large MP3"**
- The Python uploader detected an unsplit audiobook
- Re-download using the Go downloader with `m4b-tool` installed
- Or use the manual `m4b-tool split` command shown in the error message

**"EPUB processing failed"** (Go downloader)
- Ensure `ebook-convert` (Calibre) is installed and in your PATH
- Check installation: `ebook-convert --version`
- See installation instructions in Requirements section

## Go Downloader Details

- **Build/run:** `go run ./cmd/download_book -book <slug> -out ./downloads`
- **Flags:** `-book` (or `-b`) accepts a slug, `/book/<slug>`, or full english-e-reader URL; `-out` sets the destination root; `-skip-unzip` skips extracting the mp3 zip
- **Audio splitting:** Automatically detects and splits unsplit audiobooks (single MP3 > 70MB + CUE file) using `m4b-tool`
- **EPUB processing:** Automatically splits single-file EPUBs into proper chapters using `ebook-convert` (Calibre)
  - Detects chapter markers like "CHAPTER ONE", "第一章", "Chapter 1", etc.
  - Creates properly structured EPUB with one file per chapter
- **Extensibility:** Downloaders are provider-based (see `internal/downloader`). Add a new provider implementing the `Provider` interface and register it in `cmd/download_book/main.go` to support more sites

## Credits

- [mescyn](https://www.lingq.com/en/learn/fr/web/community/forum/lingq-developer-forum/python-uploading-audio-via-api) - LingQ Developer Forum
- [beeman](https://www.lingq.com/en/learn/fr/web/community/forum/lingq-developer-forum/python-example-for-creating-a-lesson-for-a-course) - LingQ Developer Forum
- [@gbouthenot](https://github.com/gbouthenot) - For making [mp3splitter-js](https://github.com/gbouthenot/mp3splitter-js)

## References

- [LingQ API Documentation](https://www.lingq.com/apidocs/)
- [Django REST Framework File Upload](https://goodcode.io/articles/django-rest-framework-file-upload/)

