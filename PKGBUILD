# PKGBUILD
# This file is what the AUR (Arch User Repository) uses to install your app.
# Users with yay/paru will run: yay -S docklens
#
# You will create a SEPARATE git repo for this:
#   https://aur.archlinux.org/packages/docklens
# Then push this file to it.

pkgname=docklens
pkgver=2.1.0            # Update this every release
pkgrel=1                # Reset to 1 on new pkgver, increment for PKGBUILD-only fixes
pkgdesc="A terminal UI for managing Docker containers, images, volumes, and networks"
arch=('x86_64' 'aarch64')
url="https://github.com/L-Jayawardhana/DockLens"
license=('MIT')
depends=('docker')      # Runtime dependency — Docker must be installed
makedepends=()          # Build-time deps — none needed since we use pre-built binaries

# These are the download URLs for the pre-built binaries from GitHub Releases
# GoReleaser produces these automatically when you push a tag
source_x86_64=("${pkgname}_${pkgver}_linux_amd64.tar.gz::https://github.com/L-Jayawardhana/DockLens/releases/download/v${pkgver}/${pkgname}_${pkgver}_linux_amd64.tar.gz")
source_aarch64=("${pkgname}_${pkgver}_linux_arm64.tar.gz::https://github.com/L-Jayawardhana/DockLens/releases/download/v${pkgver}/${pkgname}_${pkgver}_linux_arm64.tar.gz")

# SHA256 checksums — run `updpkgsums` to auto-fill these after a release
# Or copy them from the checksums.txt file in your GitHub Release
sha256sums_x86_64=('SKIP')   # Replace SKIP with actual hash after first release
sha256sums_aarch64=('SKIP')  # Replace SKIP with actual hash after first release

package() {
    # Install the binary to /usr/bin
    install -Dm755 "${pkgname}" "${pkgdir}/usr/bin/${pkgname}"
}
