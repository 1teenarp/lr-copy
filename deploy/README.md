# Deploying lr-copy on Unraid

Unraid has no persistent git workspace, so the standard deployment is a
**Docker container** built from this repository. The container runs the
`lr-copy serve` HTTP API; a host-side script triggers an import when a USB
drive is mounted.

## How it fits together

```
Unraid host
  Docker container "lr-copy"  (built from GitHub, src -> serve :8080)
    - scans USB mounts under /mnt/disks
    - copies into your NAS destination (e.g. /mnt/user/Backups)
  Unassigned Devices plugin
    - on-mount script -> curl POST /import  (autoplay)
```

## 1. Build & run the container

```bash
git clone https://github.com/1teenarp/lr-copy.git
cd lr-copy

docker build -t lr-copy .
# or
docker compose up -d --build
```

Edit `docker-compose.yml` to match your paths before running:
- `/mnt/disks` — where Unassigned Devices mounts USB drives.
- `/mnt/user/Backups/Cameras` — your NAS destination (the compose `command`
  sets this as the default destination for `/import` requests).

The container starts automatically with Unraid (`restart: unless-stopped`).

> **Tip:** if you don't want to build on Unraid, build the image on any
> machine and push it to a registry (`docker push ghcr.io/<you>/lr-copy:latest`),
> then set `image:` in compose to that reference.

## 2. HTTP API

| Method | Path | Description |
|--------|------|-------------|
| GET  | `/status` | Server + last import status (JSON) |
| POST | `/import` | Run an import (JSON body, see below) |

`POST /import` body:

```json
{
  "source": "/mnt/disks/MyUSB",
  "destination": "/mnt/user/Backups/Cameras",
  "dry_run": false,
  "dedupe": "skip",
  "workers": 8,
  "verbose": false
}
```

- `dry_run: true` returns a preview tree + counts without copying.
- If `destination` is omitted, the container's configured default is used.
- `dedupe`: `skip` | `replace` | `rename` | `ask`.

Quick check:

```bash
curl http://localhost:8080/status
curl -s -X POST http://localhost:8080/import \
  -d '{"source":"/mnt/disks/MyUSB","destination":"/mnt/user/Backups/Cameras","dry_run":true}'
```

## 3. Auto-import when a USB is plugged in

1. Unraid → **Plugins → Unassigned Devices → Scripting**.
2. Create a script set to run **On mount**.
3. Paste the contents of [`usb-trigger.sh`](usb-trigger.sh) and set the
   `DEST` variable to your destination.
4. Apply/Save.

When a USB drive is mounted, Unassigned Devices runs the script, which calls
`POST /import` against the container, copying the drive into the configured
destination. Use `"dry_run": true` first to preview.

> The script depends on the `UNASSIGNED_MOUNT` environment variable that the
> Unassigned Devices plugin exports — verify the exact variable name for your
> plugin version and adjust if needed.

## Notes

- lr-copy rejects `smb://`-style URLs; always use the **mounted filesystem
  path** (e.g. `/mnt/user/Backups/...`, `/mnt/disks/MyUSB`).
- Only one import runs at a time; a concurrent `/import` returns HTTP 409.
- The container must be able to read the USB mount and write the destination,
  which is why both are bind-mounted.
