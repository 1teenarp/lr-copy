#!/bin/bash
# Unassigned Devices "on mount" script for lr-copy autoplay.
#
# Install: Unraid -> Plugins -> Unassigned Devices -> Scripting,
# set a script that runs "On mount" (and optionally "On unmount"), paste this,
# and configure the destination. The script runs ON THE HOST and curls the
# lr-copy container (whose port 8080 is published to the host).
#
# Environment variables set by Unassigned Devices scripting (verify names in
# your UD version):
#   UNASSIGNED_MOUNT   -> the USB mount point, e.g. /mnt/disks/MyUSB
#
# Because docker-compose bind-mounts /mnt/disks into the container at the same
# path, the host mount point equals the path seen inside the container.

LRCOPY_URL="http://127.0.0.1:8080/import"
# Destination INSIDE the container (must exist under a mounted volume).
DEST="/mnt/user/Backups/Cameras"

if [ -z "$UNASSIGNED_MOUNT" ]; then
  echo "lr-copy: UNASSIGNED_MOUNT not set; nothing to do."
  exit 0
fi

# Skip anything that's not a directory mount.
[ -d "$UNASSIGNED_MOUNT" ] || exit 0

# Small delay so the filesystem settles before we scan it.
sleep 5

echo "lr-copy: importing $UNASSIGNED_MOUNT -> $DEST"
curl -sS -X POST "$LRCOPY_URL" \
  -H "Content-Type: application/json" \
  -d "{\"source\":\"$UNASSIGNED_MOUNT\",\"destination\":\"$DEST\",\"dedupe\":\"skip\"}"
