#!/usr/bin/env bash
# ===========================================================================
# GARUDA MULTI-OS RELEASE & PACKAGE MATRIX BUILDER
# ===========================================================================
# Cross-compiles 100% standalone zero-CGO (CGO_ENABLED=0) release archives
# and OS-native package manifests into dist/releases/ for:
#   1. Windows 10/11 (x64 / amd64)             -> garuda-<tag>-windows-amd64.zip
#   2. Windows 11 ARM64 (Snapdragon)           -> garuda-<tag>-windows-arm64.zip
#   3. macOS Apple Silicon (M1/M2/M3/M4 arm64) -> garuda-<tag>-darwin-arm64.tar.gz
#   4. macOS Intel (x86_64 / amd64)            -> garuda-<tag>-darwin-amd64.tar.gz
#   5. Linux x86_64 (Ubuntu/Debian/RHEL/WSL2)  -> garuda-<tag>-linux-amd64.tar.gz + .deb
#   6. Linux ARM64 & Chromebook (Crostini)     -> garuda-<tag>-linux-arm64.tar.gz + .deb
#   7. Android Termux (ARM64)                  -> garuda-<tag>-android-arm64-termux.tar.gz
#   8. FreeBSD x86_64                          -> garuda-<tag>-freebsd-amd64.tar.gz
#   9. Source & Universal Installer Bundle     -> garuda-<tag>-universal-source.tar.gz
#
# NOTE: dist/ is git-ignored and NEVER committed into Git so the repository
# and universal source tarball stay lean (~5-8 MB instead of 255 MB).
# ===========================================================================

set -euo pipefail

cd "$(dirname "$0")/.."
DEFAULT_VER="$(tr -d '[:space:]' < version.txt 2>/dev/null || true)"
[[ -z "$DEFAULT_VER" ]] && DEFAULT_VER="dev"
VERSION="${GARUDA_VERSION:-$DEFAULT_VER}"
python3 scripts/sync_docs_from_manifest.py --validate-tag "$VERSION"
[[ "$VERSION" == "$DEFAULT_VER" ]] || { echo "Release build version must match version.txt" >&2; exit 1; }
python3 scripts/sync_docs_from_manifest.py --check
SOURCE_COMMIT=$(git rev-parse --verify HEAD)
SOURCE_COMMIT_TIME=$(git show -s --format=%cI HEAD)
[[ -z "$(git status --porcelain --untracked-files=no)" ]] || { echo "Release source has tracked edits" >&2; exit 1; }
VERSION_NO_V="${VERSION#v}"
OUT_DIR="${1:-dist/releases}"
mkdir -p "$OUT_DIR"
[[ -z "$(find "$OUT_DIR" -mindepth 1 -maxdepth 1 -print -quit)" ]] || { echo "Use an empty output directory" >&2; exit 1; }

if [[ -x "$HOME/.garuda/toolchain/go/bin/go" ]]; then
    export PATH="$HOME/.garuda/toolchain/go/bin:$PATH"
fi

LDFLAGS="-s -w -X main.version=${VERSION} -X github.com/myshra777-ai/garuda/internal/buildinfo.sourceCommit=${SOURCE_COMMIT} -X github.com/myshra777-ai/garuda/internal/buildinfo.sourceCommitTime=${SOURCE_COMMIT_TIME} -X github.com/myshra777-ai/garuda/internal/buildinfo.sourceModified=false"

TARGETS=(
    "windows/amd64/garuda-${VERSION}-windows-amd64"
    "windows/arm64/garuda-${VERSION}-windows-arm64"
    "darwin/arm64/garuda-${VERSION}-darwin-arm64"
    "darwin/amd64/garuda-${VERSION}-darwin-amd64"
    "linux/amd64/garuda-${VERSION}-linux-amd64"
    "linux/arm64/garuda-${VERSION}-linux-arm64"
    "linux/arm64/garuda-${VERSION}-android-arm64-termux"
    "freebsd/amd64/garuda-${VERSION}-freebsd-amd64"
)

echo "==================================================================="
echo "Building Garuda ${VERSION} Multi-OS Release Matrix in ${OUT_DIR}/"
echo "==================================================================="

build_deb_package() {
    local arch_go="$1"
    local stage_dir="$2"
    local deb_arch="amd64"
    [[ "$arch_go" == "arm64" ]] && deb_arch="arm64"

    if ! command -v dpkg-deb >/dev/null 2>&1; then
        return 0
    fi

    local deb_root="${OUT_DIR}/deb-build-${deb_arch}"
    mkdir -p "${deb_root}/DEBIAN"
    mkdir -p "${deb_root}/usr/local/bin"
    mkdir -p "${deb_root}/usr/share/garuda/migrations"
    mkdir -p "${deb_root}/usr/share/garuda/policies"
    mkdir -p "${deb_root}/usr/share/doc/garuda"

    cp "${stage_dir}/bin/garuda" "${stage_dir}/bin/garuda-api" "${stage_dir}/bin/garuda-mcp" "${stage_dir}/bin/garuda-talon" "${deb_root}/usr/local/bin/"
    chmod 755 "${deb_root}/usr/local/bin/"*
    cp -r migrations/* "${deb_root}/usr/share/garuda/migrations/" 2>/dev/null || true
    cp -r policies/* "${deb_root}/usr/share/garuda/policies/" 2>/dev/null || true
    cp capabilities.json version.txt README.md INSTALL.md PLAYBOOK.md CHANGELOG.md RELEASE_NOTES.md "${deb_root}/usr/share/doc/garuda/" 2>/dev/null || true

    cat <<EOF > "${deb_root}/DEBIAN/control"
Package: garuda
Version: ${VERSION_NO_V}
Section: devel
Priority: optional
Architecture: ${deb_arch}
Maintainer: Rohit Mishra <myshra777@gmail.com>
Homepage: https://github.com/myshra777-ai/garuda
Description: Garuda — Local-First AI Code Change-Control, Data/Logic Audit & MCP Engine
 Deterministic compiler-grade AST analysis, active AI agent harness (Garuda Talon),
 human-in-the-loop 0.0-1.0 formula weighting, 3-tier surface criticality,
 continuous data & logic discrepancy auditing (48 Cr vs 4.8 Cr), and RFC 6962 Merkle proofs.
EOF

    dpkg-deb --build --root-owner-group "${deb_root}" "${OUT_DIR}/garuda_${VERSION_NO_V}_${deb_arch}.deb"
    rm -rf "${deb_root}"
    if [[ -f "${OUT_DIR}/garuda_${VERSION_NO_V}_${deb_arch}.deb" ]]; then
        echo "  [OK] Packaged Debian/Ubuntu installer: ${OUT_DIR}/garuda_${VERSION_NO_V}_${deb_arch}.deb"
    fi
}

for entry in "${TARGETS[@]}"; do
    IFS='/' read -r GOOS GOARCH PKG_NAME <<< "$entry"
    EXT=""
    [[ "$GOOS" == "windows" ]] && EXT=".exe"

    STAGE_DIR="${OUT_DIR}/${PKG_NAME}"
    mkdir -p "${STAGE_DIR}/bin" "${STAGE_DIR}/docs" "${STAGE_DIR}/scripts"

    echo "[*] Cross-compiling ${PKG_NAME} (${GOOS}/${GOARCH}, CGO_ENABLED=0)..."
    CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -mod=readonly -trimpath -ldflags="$LDFLAGS" -o "${STAGE_DIR}/bin/garuda${EXT}" ./cmd/garuda
    CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -mod=readonly -trimpath -ldflags="$LDFLAGS" -o "${STAGE_DIR}/bin/garuda-api${EXT}" ./cmd/garuda-api
    CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -mod=readonly -trimpath -ldflags="$LDFLAGS" -o "${STAGE_DIR}/bin/garuda-mcp${EXT}" ./cmd/garuda-mcp
    CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -mod=readonly -trimpath -ldflags="$LDFLAGS" -o "${STAGE_DIR}/bin/garuda-talon${EXT}" ./cmd/garuda-talon
    echo "prebuilt" > "${STAGE_DIR}/bin/.build_stamp"
    printf '%s\n' "$SOURCE_COMMIT" > "${STAGE_DIR}/SOURCE_COMMIT"

    cp -r migrations policies cmd internal "${STAGE_DIR}/"
    cp go.mod go.sum capabilities.json version.txt action.yml setup.sh setup.ps1 install.sh install.ps1 README.md INSTALL.md PLAYBOOK.md CHANGELOG.md EVIDENCE.md LICENSE "${STAGE_DIR}/" 2>/dev/null || true
    [[ -f RELEASE_NOTES.md ]] && cp RELEASE_NOTES.md "${STAGE_DIR}/"
    cp docs/*.md "${STAGE_DIR}/docs/" 2>/dev/null || true
    cp scripts/mcp_verify.py scripts/sync_docs_from_manifest.py scripts/fetch_release.py scripts/verify_installed_release.py "${STAGE_DIR}/scripts/" 2>/dev/null || true

    if [[ "$GOOS" == "windows" ]]; then
        if command -v zip >/dev/null 2>&1; then
            (cd "$OUT_DIR" && zip -qr "${PKG_NAME}.zip" "${PKG_NAME}")
        elif command -v python3 >/dev/null 2>&1; then
            python3 -c 'import shutil, sys; shutil.make_archive(sys.argv[1], "zip", sys.argv[2], sys.argv[3])' "${OUT_DIR}/${PKG_NAME}" "$OUT_DIR" "$PKG_NAME"
        else
            tar -czf "${OUT_DIR}/${PKG_NAME}.tar.gz" -C "$OUT_DIR" "${PKG_NAME}"
        fi
        echo "  [OK] Packaged ${OUT_DIR}/${PKG_NAME}.zip"
    else
        tar -czf "${OUT_DIR}/${PKG_NAME}.tar.gz" -C "$OUT_DIR" "${PKG_NAME}"
        echo "  [OK] Packaged ${OUT_DIR}/${PKG_NAME}.tar.gz"
        if [[ "$GOOS" == "linux" && "$PKG_NAME" != *"android"* && "$VERSION" != *-* ]]; then
            build_deb_package "$GOARCH" "$STAGE_DIR"
        fi
    fi

    rm -rf "$STAGE_DIR"
done

# Package lean universal source & 1-command installer archive (strictly excluding dist/, bin/, .git/, .garuda/)
STAGE_SRC="${OUT_DIR}/garuda-${VERSION}-universal"
mkdir -p "$STAGE_SRC"
git archive "$SOURCE_COMMIT" | tar -xf - -C "$STAGE_SRC"
printf '%s\n' "$SOURCE_COMMIT" > "$STAGE_SRC/SOURCE_COMMIT"
tar -czf "${OUT_DIR}/garuda-${VERSION}-universal-source.tar.gz" -C "$OUT_DIR" "garuda-${VERSION}-universal"
rm -rf "$STAGE_SRC"
echo "  [OK] Packaged lean ${OUT_DIR}/garuda-${VERSION}-universal-source.tar.gz"

# Copy 1-click installer scripts & release notes into OUT_DIR for direct GitHub Release attachment
cp install.sh install.ps1 setup.sh setup.ps1 capabilities.json version.txt "${OUT_DIR}/" 2>/dev/null || true
[[ -f RELEASE_NOTES.md ]] && cp RELEASE_NOTES.md "${OUT_DIR}/RELEASE_NOTES_${VERSION}.md"

# Generate the exact build identity and checksum every distributable file.
python3 - "$OUT_DIR" "$VERSION" "$SOURCE_COMMIT" <<'PYTHON'
import json
from pathlib import Path
import subprocess
import sys
out, version, commit = sys.argv[1:]
identity = {"version": version, "source_commit": commit,
            "go_toolchain": subprocess.check_output(["go", "version"], text=True).strip(),
            "cgo_enabled": False, "flags": ["-mod=readonly", "-trimpath", "-s -w", "-X main.version", "-X buildinfo.sourceCommit"]}
Path(out, "release-provenance.json").write_text(json.dumps(identity, indent=2) + "\n")
PYTHON
(
    cd "$OUT_DIR"
    shopt -s nullglob
    assets=(*.tar.gz *.zip *.deb *.sh *.ps1 *.json *.md version.txt)
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum -- "${assets[@]}" > SHA256SUMS.txt
    else
        shasum -a 256 -- "${assets[@]}" > SHA256SUMS.txt
    fi
)
echo "  [OK] Generated ${OUT_DIR}/SHA256SUMS.txt"
echo "==================================================================="
echo "[SUCCESS] All Garuda ${VERSION} multi-OS release packages built in ${OUT_DIR}/"
echo "NOTE: dist/ is git-ignored; attach ${OUT_DIR}/* to GitHub Releases via 'gh release upload' or CI."
echo "==================================================================="
