#!/usr/bin/env sh
set -eu

VERSION="${1:?version required}"
ARCH="${2:?architecture required (amd64 or arm64)}"
APP="gimble-ros"

case "$ARCH" in
  amd64|arm64) ;;
  *)
    echo "unsupported arch: $ARCH" >&2
    exit 1
    ;;
esac

GIM_PATH="dist/gim-linux-${ARCH}"
TELEMETRY_PATH="dist/telemetry-linux-${ARCH}"
if [ ! -f "$GIM_PATH" ] || [ ! -f "$TELEMETRY_PATH" ]; then
  echo "missing binaries: run 'make build-linux'" >&2
  exit 1
fi

PKG_ROOT=".pkg/${APP}_${VERSION}_${ARCH}"
rm -rf "$PKG_ROOT"
mkdir -p "$PKG_ROOT/DEBIAN" "$PKG_ROOT/usr/bin"

install -m 0755 "$GIM_PATH" "$PKG_ROOT/usr/bin/gim"
install -m 0755 "$TELEMETRY_PATH" "$PKG_ROOT/usr/bin/gimble-telemetry"

cat > "$PKG_ROOT/DEBIAN/control" <<CONTROL
Package: ${APP}
Version: ${VERSION}
Section: utils
Priority: optional
Architecture: ${ARCH}
Maintainer: Gimble Team <dev@gimble.dev>
Suggests: babeltrace2
Description: Gimble ROS — robotics debugging CLI and telemetry server
 ROS2 system context collection, gim CLI, and HTTP telemetry server for AI-assisted debugging.
CONTROL

dpkg-deb --build "$PKG_ROOT" "dist/${APP}_${VERSION}_${ARCH}.deb"
echo "Created dist/${APP}_${VERSION}_${ARCH}.deb"
