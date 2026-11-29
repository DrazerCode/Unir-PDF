#!/usr/bin/env bash
# Publica una versión nueva de la app (plantilla del módulo Actualizador).
#
#   1. Lee la versión de las constantes versionNum / version (ver ARCHIVO_VERSION).
#   2. Ejecuta las pruebas y compila (PROBAR, COMPILAR).
#   3. Sube el ejecutable a GitHub (CARPETA/EXE).
#   4. DESPUÉS sube CARPETA/version.json apuntando a ESE commit, con su huella
#      SHA-256. Las apps instaladas leen este archivo para saber si hay versión
#      nueva; ir en este orden evita anunciar un ejecutable que aún no existe.
#
# Configuración: archivo actualizador.conf junto a este script (ver ejemplo).
# Variables opcionales al llamar: MENSAJE (título del commit) y PIE (resto).
set -euo pipefail
cd "$(dirname "$0")"
source ./actualizador.conf

: "${REPO:?Falta REPO en actualizador.conf}"
: "${EXE:?Falta EXE en actualizador.conf}"
ARCHIVO_VERSION="${ARCHIVO_VERSION:-main.go}"
CARPETA="${CARPETA:-descarga}"
RAMA="${RAMA:-main}"

NUM=$(sed -n 's/^\s*versionNum\s*=\s*"\(.*\)"/\1/p' "$ARCHIVO_VERSION" | head -1)
NOMBRE=$(sed -n 's/^\s*version\s*=\s*"\(.*\)"/\1/p' "$ARCHIVO_VERSION" | head -1)
[ -n "$NUM" ] && [ -n "$NOMBRE" ] || { echo "No encuentro versionNum/version en $ARCHIVO_VERSION"; exit 1; }
echo "Publicando $NOMBRE ($NUM) de $REPO"

# Versión en las propiedades del .exe (si el proyecto usa go-winres).
if [ -f winres/winres.json ]; then
python3 - "$NUM" "$NOMBRE" <<'PY'
import json, sys
num, nombre = sys.argv[1], sys.argv[2]
cuatro = ".".join((num.split(".") + ["0"] * 4)[:4])
p = "winres/winres.json"; d = json.load(open(p))
v = d["RT_VERSION"]["#1"]["0000"]
v["fixed"]["file_version"] = v["fixed"]["product_version"] = cuatro
for lang in v["info"].values():
    lang["FileVersion"] = cuatro
    lang["ProductVersion"] = nombre
json.dump(d, open(p, "w"), indent=2)
PY
fi

if [ -n "${PROBAR:-}" ]; then eval "$PROBAR"; fi
eval "$COMPILAR"
mkdir -p "$CARPETA"
cp "$EXE" "$CARPETA/$(basename "$EXE")"

git add -A
git commit -q -m "${MENSAJE:-$NOMBRE}" -m "${PIE:-}"
git push -q origin "$RAMA"
H=$(git rev-parse HEAD)

ARCH="$CARPETA/$(basename "$EXE")"
SHA=$(sha256sum "$ARCH" | cut -d' ' -f1)
TAM=$(stat -c %s "$ARCH")
cat > "$CARPETA/version.json" <<JSON
{
  "version": "$NUM",
  "nombre": "$NOMBRE",
  "url": "https://raw.githubusercontent.com/$REPO/$H/$ARCH",
  "sha256": "$SHA",
  "tamano": $TAM
}
JSON
git add "$CARPETA/version.json"
git commit -q -m "Anunciar $NOMBRE" -m "${PIE:-}"
git push -q origin "$RAMA"

echo "Publicado. Descarga directa:"
echo "https://github.com/$REPO/raw/$H/$ARCH"
