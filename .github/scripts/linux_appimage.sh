#!/usr/bin/env bash
# Makes the AppImage of Linux: the program with GTK 3 and WebKitGTK 4.1 inside, for a system
# without them or where nothing can be installed (SteamOS, on a Steam Deck). Runs where the
# program was built, with the packages of the build installed (build.yml).
#   linux_appimage.sh <program> <AppImage>
set -euo pipefail

program="$1"
output="$2"
arch="$(uname -m)"
tools="${RUNNER_TEMP:-/tmp}/appimage-tools"
mkdir -p "${tools}"

# the tools, at a version and with their checksums: linuxdeploy gathers the libraries, its
# plugin of GTK the themes, schemas and loaders, and its plugin of AppImage makes the file
fetch() {
	local name="$1" address="$2" sum="$3"
	if [ ! -f "${tools}/${name}" ]; then
		curl -fsSL --retry 3 -o "${tools}/${name}.part" "${address}"
		mv "${tools}/${name}.part" "${tools}/${name}"
	fi
	echo "${sum}  ${tools}/${name}" | sha256sum -c -
	chmod 755 "${tools}/${name}"
}
case "${arch}" in
	x86_64)
		fetch linuxdeploy-x86_64.AppImage \
			https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-x86_64.AppImage \
			c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d
		fetch linuxdeploy-plugin-appimage-x86_64.AppImage \
			https://github.com/linuxdeploy/linuxdeploy-plugin-appimage/releases/download/1-alpha-20250213-1/linuxdeploy-plugin-appimage-x86_64.AppImage \
			992d502a248e14ab185448ddf6f6e7d25558cb84d4623c354c3af350c25fccb3
		;;
	*)
		echo "no AppImage for ${arch}" >&2
		exit 1
		;;
esac
fetch linuxdeploy-plugin-gtk.sh \
	https://raw.githubusercontent.com/linuxdeploy/linuxdeploy-plugin-gtk/7a3fbc31a9e5075073ff8790f26effbac5f84453/linuxdeploy-plugin-gtk.sh \
	b0f4cbc684a0103a9651f0955b635eaea0096b3a66c0f5a2c2aa337960375171
export PATH="${tools}:${PATH}"
# the tools are AppImages too: they run unpacked, with no FUSE needed
export APPIMAGE_EXTRACT_AND_RUN=1

appdir="$(mktemp -d)/AppDir"
mkdir -p "${appdir}/usr/bin"
install -m 755 "${program}" "${appdir}/usr/bin/nxpress"

# WebKitGTK draws the page in processes of its own, which it starts from a folder written in its
# library. They go in the same folder under usr/ of the AppImage, and the library is told the
# folder relative to usr/ ("." and slashes, to keep its length), the folder the window of NXPress
# works in when it runs from an AppImage (appimage.go)
system_webkit="/usr/lib/${arch}-linux-gnu/webkit2gtk-4.1"
bundled_webkit="${appdir}/usr/lib/${arch}-linux-gnu/webkit2gtk-4.1"
mkdir -p "${bundled_webkit}"
cp -a "${system_webkit}/." "${bundled_webkit}/"

export DEPLOY_GTK_VERSION=3
deps_only=()
while IFS= read -r -d '' file; do
	deps_only+=(--deploy-deps-only "${file}")
done < <(find "${bundled_webkit}" -type f \( -name 'WebKit*Process' -o -name '*.so' \) -print0)
"${tools}/linuxdeploy-${arch}.AppImage" --appdir "${appdir}" \
	--executable "${appdir}/usr/bin/nxpress" \
	--desktop-file build/linux/nxpress.desktop \
	--icon-file build/linux/nxpress.png \
	"${deps_only[@]}" \
	--plugin gtk

library="$(find "${appdir}/usr/lib" -maxdepth 1 -name 'libwebkit2gtk-4.1.so*' -type f | head -n 1)"
if [ -z "${library}" ] || ! grep -q -a "${system_webkit}" "${library}"; then
	echo "the library of WebKitGTK does not name ${system_webkit}" >&2
	exit 1
fi
relative="././/lib/${arch}-linux-gnu/webkit2gtk-4.1"
if [ "${#relative}" -ne "${#system_webkit}" ]; then
	echo "the folder of WebKitGTK changes length" >&2
	exit 1
fi
sed -i "s|${system_webkit}|${relative}|g" "${library}"

"${tools}/linuxdeploy-${arch}.AppImage" --appdir "${appdir}" --output appimage
made="$(ls -t NXPress*.AppImage | head -n 1)"
mv "${made}" "${output}"
chmod 755 "${output}"
ls -l "${output}"
