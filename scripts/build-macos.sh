#!/bin/bash
# Build on a Mac with Go and the Xcode Command Line Tools.
set -euo pipefail
cd "$(dirname "$0")/.."

product=TodoX
identifier=io.github.yuands9.todox
dist="$PWD/dist"
channel=stable
if [[ "${1:-}" == "--preview" ]]; then
    product=TodoX-Preview
    identifier+=.preview
    dist+=/preview
    channel=preview
    shift
fi
if [[ $# != 0 || "$(uname -s)" != Darwin ]]; then
    echo "Usage (on macOS): scripts/build-macos.sh [--preview]" >&2
    exit 2
fi

arch=$(go env GOARCH)
if [[ "$arch" != "$(go env GOHOSTARCH)" ]]; then dist+="/$arch"; fi
mkdir -p "$dist"
stage=$(mktemp -d "$dist/.todox-build.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
app="$stage/$product.app"
contents="$app/Contents"
resources="$contents/Resources"
mkdir -p "$contents/MacOS" "$resources"
export CGO_ENABLED=1 GOOS=darwin MACOSX_DEPLOYMENT_TARGET=13.0
# Match the executable's architecture, including cross-builds on another Mac.
case "$arch" in
    arm64) clang_arch=arm64 ;;
    amd64) clang_arch=x86_64 ;;
    *) echo "Unsupported macOS architecture: $arch" >&2; exit 2 ;;
esac
export CC="clang -arch $clang_arch"
go build -trimpath -ldflags "-s -w -X main.buildChannel=$channel -X main.todoBuild=$(date +%F)" \
    -o "$contents/MacOS/$product" ./cmd/todox
version=$(sed -n 's/^var todoVersion = "\([0-9.]*\)"$/\1/p' cmd/todox/releases.go)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]

sips -s format tiff -z 512 512 internal/desktop/assets/tx-light.png --out "$stage/icon.tiff" >/dev/null
tiff2icns "$stage/icon.tiff" "$resources/TodoX.icns"
cat > "$contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleIdentifier</key><string>$identifier</string>
    <key>CFBundleName</key><string>$product</string>
    <key>CFBundleDisplayName</key><string>$product</string>
    <key>CFBundleExecutable</key><string>$product</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleIconFile</key><string>TodoX.icns</string>
    <key>CFBundleShortVersionString</key><string>$version</string>
    <key>CFBundleVersion</key><string>$version</string>
    <key>CFBundleDevelopmentRegion</key><string>zh_CN</string>
    <key>LSMinimumSystemVersion</key><string>$MACOSX_DEPLOYMENT_TARGET</string>
    <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST
plutil -lint "$contents/Info.plist"

go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/todox \
    | sort -u > "$stage/modules"
echo "Go standard library|$(go env GOROOT)" >> "$stage/modules"
{
    while IFS='|' read -r module directory; do
        [[ -n "$directory" ]] || continue
        printf '\n===== %s =====\n' "$module"
        for file in "$directory"/LICENSE* "$directory"/COPYING* "$directory"/NOTICE* "$directory"/THIRD_PARTY_NOTICES.md; do
            if [[ -f "$file" ]]; then
                printf '\n--- %s ---\n' "$(basename "$file")"
                cat "$file"
            fi
        done
    done < "$stage/modules"
    printf '\n===== Pinyin search data =====\n'
    cat cmd/todox/assets/pinyin-LICENSE.txt
    printf '\n===== AI provider icons =====\n'
    cat cmd/todox/assets/ai-providers/LICENSE.txt
} > "$resources/THIRD-PARTY-NOTICES.txt"

archive="$product-macos-$arch.zip"
if [[ "$channel" == stable && -n "${TODOX_MAC_SIGN_IDENTITY:-}${TODOX_MAC_NOTARY_PROFILE:-}" ]]; then
    : "${TODOX_MAC_SIGN_IDENTITY:?Developer ID Application signing identity is required}"
    : "${TODOX_MAC_NOTARY_PROFILE:?A notarytool keychain profile is required}"
    keychain=()
    if [[ -n "${TODOX_MAC_SIGN_KEYCHAIN:-}" ]]; then keychain=(--keychain "$TODOX_MAC_SIGN_KEYCHAIN"); fi
    codesign --force --options runtime --timestamp --sign "$TODOX_MAC_SIGN_IDENTITY" ${keychain[@]+"${keychain[@]}"} "$app"
    codesign --verify --strict "$app"
    ditto -c -k --keepParent "$app" "$stage/notarization.zip"
    xcrun notarytool submit "$stage/notarization.zip" --keychain-profile "$TODOX_MAC_NOTARY_PROFILE" \
        ${keychain[@]+"${keychain[@]}"} --wait --output-format plist > "$stage/notary.plist"
    if [[ $(plutil -extract status raw "$stage/notary.plist") != Accepted ]]; then
        plutil -p "$stage/notary.plist" >&2
        exit 1
    fi
    xcrun stapler staple "$app"
    xcrun stapler validate "$app"
    # Preserve the stapled ticket in the exact ZIP users download.
    ditto -c -k --keepParent "$app" "$stage/$archive"
else
    codesign --force --sign - "$app"
    ditto --norsrc --noextattr -c -k --keepParent "$app" "$stage/$archive"
fi
codesign --verify --strict "$app"
# Keep the installed bundle available throughout replacement. BSD mv cannot
# atomically replace a nonempty directory, so use the native exchange syscall.
clang -x c - -o "$stage/publish" <<'C'
#include <errno.h>
#include <stdio.h>

int main(int argc, char **argv) {
    if (argc != 5) return 1;
    const char *app = argv[1], *installed = argv[2];
    int exchanged = renamex_np(app, installed, RENAME_SWAP) == 0;
    if (!exchanged && (errno != ENOENT || renamex_np(app, installed, RENAME_EXCL) != 0)) {
        perror(installed);
        return 1;
    }
    if (rename(argv[3], argv[4]) == 0) return 0;
    perror(argv[4]);
    if ((exchanged ? renamex_np(app, installed, RENAME_SWAP) : rename(installed, app)) != 0) {
        perror("restore previous build");
        return 2;
    }
    return 1;
}
C
if [[ -e "$dist/$product.app" && ! -d "$dist/$product.app" || -L "$dist/$product.app" ]]; then
    echo "Expected an application directory at $dist/$product.app" >&2
    exit 1
fi
"$stage/publish" "$app" "$dist/$product.app" "$stage/$archive" "$dist/$archive" || {
    status=$?
    if [[ "$status" == 2 ]]; then
        trap - EXIT
        echo "Build recovery files retained in $stage" >&2
    fi
    exit "$status"
}
echo "$dist/$product.app"
LC_ALL=C shasum -a 256 "$dist/$archive"
