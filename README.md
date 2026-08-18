# lr-copy

A lightweight **Lightroom-style import utility** written in Go. It copies photographs/videos from
external media (SD card, USB, or any path) into an organized library on a destination drive,
sorting files by their EXIF **capture date** instead of the import date.

The tool is deliberately simple to start: a CLI that scans source folders, reads EXIF, copies
into a date-based structure, and handles duplicate files gracefully.

---

## Features

- **Recursive scanning** of any source path (SD card, USB drive, camera folder, etc.).
- **EXIF-based dating** — folders are created from the date the photo was **taken**, not copied.
- **Default destination structure**:
  ```
  BASE_DIR/YYYY/YYYY-MM-DD/<filename>.<ext>
  ```
  e.g. `~/Pictures/2024/2024-07-03/DSC_0123.jpg`
- **Custom strategy** via an interactive **wizard** or a **config file** for non-default layouts
  (prefixes/suffixes, custom folder patterns, custom naming).
- **Deduplication** with per-conflict decisions:
  - `skip` — keep the existing file (default)
  - `replace` — overwrite the destination
  - `rename` — auto-increment the filename (`_1`, `_2`, …)
  - `ask` — prompt for each conflict (batch options: skip all / replace all / rename all)
- **Dry-run mode** — preview what would happen without touching any files.
- **Config file support** — defaults live in `lr-copy.yaml`; CLI flags override them.

---

## Usage

```bash
# Copy with defaults (interactive source/dest prompts if not given)
lr-copy --source /media/SD_CARD --destination ~/Pictures

# Use a config file for a custom strategy
lr-copy --config ~/.config/lr-copy.yaml

# Preview without copying
lr-copy --source /media/SD_CARD --destination ~/Pictures --dry-run
```

### CLI flags

| Flag                | Description                                      | Default        |
|---------------------|--------------------------------------------------|----------------|
| `--source`          | Source directory (external media path)           | *(prompt)*     |
| `--destination`     | Destination base directory                       | *(prompt)*     |
| `--config`          | Path to a YAML config file                       | `lr-copy.yaml` |
| `--wizard`          | Force the interactive strategy wizard            | `false`        |
| `--dry-run`         | Preview actions, copy nothing                    | `false`        |
| `--dedupe`          | `skip` \| `replace` \| `rename` \| `ask`         | `skip`         |
| `--extensions`      | Comma-separated file types to import             | *(defaults)*   |
| `--verbose`         | Log every file copied                            | `false`        |

### HTTP server (auto-import / Unraid)

`lr-copy serve` runs a lightweight HTTP API so a host script (e.g. an Unraid
"USB mounted" hook) can trigger imports:

```bash
lr-copy serve --listen :8080 --destination /mnt/user/Backups/Cameras
```

| Method | Path     | Description |
|--------|----------|-------------|
| GET  | `/status` | Server + last import status (JSON) |
| POST | `/import` | Run an import (JSON body) |

```bash
# Preview without copying:
curl -s -X POST localhost:8080/import \
  -d '{"source":"/mnt/disks/MyUSB","destination":"/mnt/user/Backups/Cameras","dry_run":true}'

# Actually import:
curl -s -X POST localhost:8080/import \
  -d '{"source":"/mnt/disks/MyUSB","destination":"/mnt/user/Backups/Cameras","dedupe":"skip"}'
```

Body fields: `source`, `destination` (optional — falls back to the server
default), `dry_run`, `dedupe`, `workers`, `verbose`. Only one import runs at a
time (concurrent requests get HTTP 409).

See [`deploy/README.md`](deploy/README.md) for a full **Unraid** deployment
guide: a `Dockerfile` + `docker-compose.yml` build/run the container, and an
Unassigned Devices **on-mount script** (`deploy/usb-trigger.sh`) auto-imports
USB drives when they're plugged in.

---

## Configuration

Config is optional. If present, it replaces interactive prompts for a non-default strategy.
Defaults are used for anything omitted.

```yaml
# lr-copy.yaml
source: "/media/SD_CARD"
destination: "/home/user/Pictures"

strategy:
  # When false, the default structure is used:
  #   <destination>/<YYYY>/<YYYY-MM-DD>/<name><suffix>.<ext>
  enabled: true
  # Folder pattern. Available tokens:
  #   {{BASE}}       destination base dir
  #   {{YYYY}}       capture year           e.g. 2024
  #   {{YYYY-MM-DD}} capture date           e.g. 2024-07-03
  #   {{YYYY-MM}}    capture month          e.g. 2024-07
  #   {{CAMERA}}     camera make/model (optional)
  structure: "{{BASE}}/{{YYYY}}/{{YYYY-MM-DD}}"

  # Filename modification (applied to the original name)
  prefix: "IMG_"
  suffix: "_orig"

file_types:
  images: [".jpg", ".jpeg", ".png", ".tif", ".tiff", ".dng", ".cr2", ".nef", ".arw", ".heic"]
  videos: [".mp4", ".mov", ".m4v"]

dedupe:
  # skip | replace | rename | ask
  mode: "skip"
```

---

## How it works

1. **Scan** — Walk the source tree recursively, collecting files whose extensions match the
   configured file types.
2. **Read EXIF** — Extract the EXIF *DateTimeOriginal* tag to determine the capture date. If it is
   missing or unreadable, fall back to the file's modification time (and log a warning).
3. **Compute target path** — Apply the destination structure (default or configured) and any
   filename prefix/suffix.
4. **Deduplicate** — If the target already exists, apply the dedupe policy.
5. **Copy (exact)** — Copy the file **byte-for-byte identical** to the source; it is never
   re-encoded or re-processed. On Linux this uses `copy_file_range` so the data moves entirely in
   the kernel (see `internal/copy/copy_linux.go`); on macOS and other platforms it uses a portable
   fallback with identical output (see `internal/copy/copy_other.go`). Metadata (permissions,
   modification time) is preserved.
6. **Report** — Summarize files imported, skipped, replaced, renamed, and any errors.

---

## Project layout

```
.
├── main.go                 # entrypoint: CLI + "serve" HTTP subcommand
├── lr-copy.example.yaml    # example config (optional)
├── go.mod                  # Go module github.com/1teenarp/lr-copy
├── internal/
│   ├── config/             # config loading & defaults + CLI flag merge
│   ├── wizard/             # interactive strategy wizard
│   ├── scanner/            # recursive source scanning
│   ├── exif/               # EXIF capture-date extraction (+ mtime fallback)
│   ├── path/               # destination path & naming computation
│   ├── preview/            # dry-run/pre-commit tree renderer
│   ├── importer/           # shared import pipeline (scan -> plan -> copy)
│   ├── server/             # lightweight HTTP API (status + trigger import)
│   └── copy/               # exact copy + worker pool + dedupe
├── deploy/                 # Unraid deployment (Dockerfile, compose, scripts)
├── Dockerfile              # multi-stage container build
└── docker-compose.yml      # Unraid compose example
```

## Roadmap

- [x] Project plan & README
- [x] CLI skeleton + flags + config loading
- [x] Source scanner (recursive, extension filter)
- [x] EXIF date extraction (+ fallback to mtime)
- [x] Path/naming computation (default + custom tokens)
- [x] Copy engine — kernel `copy_file_range` exact copy + parallel worker pool
- [x] Dedupe modes: skip / replace / rename / ask (with batch all)
- [x] Interactive wizard for custom strategy
- [x] Dry-run preview tree
- [x] HTTP `serve` API (status + trigger import)
- [x] Unraid deployment (Dockerfile, compose, USB-trigger script)
- [x] Tests (scanner, path, preview, copy, exif, server) + end-to-end verification
- [ ] (Later) Preview thumbnails, import collections, watches

---

## Install & build

Build the binary from the repo root (requires Go 1.23+):

```bash
go build -o lr-copy .
```

Or install it onto your `PATH` from source:

```bash
go install github.com/1teenarp/lr-copy@latest
```

Run the test suite:

```bash
go test ./...
```

The repository is fully self-contained: a clone can be built and installed with
the commands above (the only external pieces are the Go toolchain and the
dependencies pinned in `go.mod`).

### Dependencies

- `github.com/rwcarlsen/goexif/exif` — EXIF tag parsing (capture date)
- `gopkg.in/yaml.v3` — config file parsing
- `golang.org/x/sys/unix` — `copy_file_range` kernel-level exact copy
