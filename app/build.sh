#!/bin/sh
# Construit l'application dans app/dist/, au numéro de version de index.html (constante VERSION).
# Usage : ./build.sh [windows/amd64 | linux/amd64 | darwin/arm64 ...]     (défaut : windows/amd64)
set -eu
cd "$(dirname "$0")"
VERSION=$(sed -n "s/^const VERSION = '\([^']*\)'.*/\1/p" ../index.html)
[ -n "$VERSION" ] || { echo "VERSION introuvable dans index.html" >&2; exit 1; }
mkdir -p web dist
cp ../index.html web/index.html
export CGO_ENABLED=0
for target in "${@:-windows/amd64}"; do
  os=${target%/*} arch=${target#*/}
  flags="-s -w" out="dist/DashGallery-$VERSION-$os-$arch"
  if [ "$os" = windows ]; then
    # Icône, numéro de version et netteté sur les écrans à forte densité
    go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch "$arch" \
      --product-version "$VERSION.0" --file-version "$VERSION.0"
    flags="$flags -H windowsgui" out="dist/DashGallery-$VERSION.exe"
    [ "$arch" = amd64 ] || out="dist/DashGallery-$VERSION-$arch.exe"
  fi
  GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$flags" -o "$out" .
  echo "app/$out"
done
