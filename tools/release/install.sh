#!/bin/sh
# Installs Forma for you (no root needed) from the unpacked release:
#
#     ./install.sh             install, or update an installed copy
#     ./install.sh --uninstall take it away again
#
# The program goes to ~/.local/share/forma (a folder of yours, so Forma can
# update itself there), a `forma` command to ~/.local/bin, and a menu entry
# with its icon that also opens .forma files. Set FORMA_HOME to put the
# program elsewhere.
set -eu

data=${XDG_DATA_HOME:-$HOME/.local/share}
home=${FORMA_HOME:-$data/forma}
bin=$HOME/.local/bin
apps=$data/applications
icons=$data/icons/hicolor
mime=$data/mime/packages
here=$(cd "$(dirname "$0")" && pwd)

refresh() {
	command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q "$apps" || true
	command -v update-mime-database >/dev/null 2>&1 && update-mime-database "$data/mime" || true
	command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "$icons" || true
}

# remove_program takes Forma's own files out of its folder, and the folder
# too once empty: never the whole of it, which may hold designs saved there
# or, with FORMA_HOME, other files.
remove_program() {
	for f in forma install.sh LICENSE README.md \
		icons/forma_48.png icons/forma_128.png icons/forma_256.png \
		assets/fonts/CREDITS.txt assets/fonts/Inter-Medium.ttf assets/fonts/fa-solid-900.ttf; do
		rm -f "$home/$f" "$home/$f".*forma-old # and what updates replaced
	done
	rm -rf "$home"/.forma-update-*
	for d in "$home/assets/fonts" "$home/assets" "$home/icons" "$home"; do
		rmdir "$d" 2>/dev/null || true
	done
	[ ! -d "$home" ] || echo "Left what isn't Forma's own in $home."
}

if [ "${1:-}" = "--uninstall" ]; then
	remove_program
	rm -f "$bin/forma" "$apps/forma.desktop" "$mime/forma.xml"
	for s in 48 128 256; do rm -f "$icons/${s}x${s}/apps/forma.png"; done
	refresh
	echo "Forma is uninstalled. Your designs and settings (~/.config/Forma) are left alone."
	exit 0
fi

[ -x "$here/forma" ] || { echo "install.sh: run it from the unpacked Forma folder" >&2; exit 1; }

if [ "$here" != "$home" ]; then
	# a folder somebody picked: never over their files
	if [ -n "${FORMA_HOME:-}" ] && [ -d "$home" ] && [ ! -e "$home/forma" ] && [ -n "$(ls -A "$home")" ]; then
		echo "install.sh: $home has other files in it; set FORMA_HOME to a folder just for Forma" >&2
		exit 1
	fi
	mkdir -p "$home"
	# over what is there: installing a newer release updates it
	cp -R "$here/." "$home/"
fi
chmod 755 "$home/forma"

mkdir -p "$bin" "$apps" "$mime"
ln -sf "$home/forma" "$bin/forma"
for s in 48 128 256; do
	if [ -f "$home/icons/forma_$s.png" ]; then
		mkdir -p "$icons/${s}x${s}/apps"
		cp "$home/icons/forma_$s.png" "$icons/${s}x${s}/apps/forma.png"
	fi
done

cat > "$mime/forma.xml" <<'XML'
<?xml version="1.0" encoding="UTF-8"?>
<mime-info xmlns="http://www.freedesktop.org/standards/shared-mime-info">
  <mime-type type="application/x-forma">
    <comment>Forma design</comment>
    <glob pattern="*.forma"/>
    <icon name="forma"/>
  </mime-type>
</mime-info>
XML

cat > "$apps/forma.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=Forma
GenericName=3D CAD
Comment=Parametric 3D CAD
Exec="$home/forma" %f
Icon=forma
Terminal=false
Categories=Graphics;3DGraphics;Engineering;
MimeType=application/x-forma;
StartupWMClass=forma
DESKTOP

refresh
command -v xdg-mime >/dev/null 2>&1 && xdg-mime default forma.desktop application/x-forma || true

echo "Forma is installed in $home."
case ":$PATH:" in
*":$bin:"*) echo "Start it from your applications menu, or type: forma" ;;
*) echo "Start it from your applications menu, or run $bin/forma ($bin isn't on your PATH)." ;;
esac
command -v zenity >/dev/null 2>&1 || command -v kdialog >/dev/null 2>&1 ||
	echo "For Forma's file dialogs, install zenity (or kdialog), e.g.: sudo apt install zenity"
