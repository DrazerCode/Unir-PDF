#!/usr/bin/env bash
# Publica una versión nueva de Unir PDF:
#   1. Compila UnirPDF.exe con la versión indicada en main.go (versionNum / version).
#   2. Lo sube a GitHub (descarga/UnirPDF.exe).
#   3. Sube descarga/version.json apuntando a ESE commit, con la huella SHA-256.
#      Las apps instaladas leen este archivo para saber si hay versión nueva.
# El paso 3 va después del 2 para no anunciar nunca un .exe que aún no existe.
set -euo pipefail
cd "$(dirname "$0")"

REPO="DrazerCode/Unir-PDF"
NUM=$(sed -n 's/^\s*versionNum = "\(.*\)"/\1/p' main.go)
NOMBRE=$(sed -n 's/^\s*version    = "\(.*\)"/\1/p' main.go)
[ -n "$NUM" ] && [ -n "$NOMBRE" ] || { echo "No encuentro versionNum/version en main.go"; exit 1; }
echo "Publicando $NOMBRE ($NUM)"

# Versión en las propiedades del .exe
python3 - "$NUM" "$NOMBRE" <<'PY'
import json, sys
num, nombre = sys.argv[1], sys.argv[2]
cuatro = ".".join((num.split(".") + ["0"] * 4)[:4])
p = "winres/winres.json"; d = json.load(open(p))
v = d["RT_VERSION"]["#1"]["0000"]
v["fixed"]["file_version"] = v["fixed"]["product_version"] = cuatro
v["info"]["0409"]["FileVersion"] = cuatro
v["info"]["0409"]["ProductVersion"] = nombre.replace("Beta ", "") + " beta"
json.dump(d, open(p, "w"), indent=2)
PY

go test ./actualizador ./conversor ./nombre ./lista ./visor
"$(go env GOPATH)/bin/go-winres" make --arch amd64
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o UnirPDF.exe .
cp UnirPDF.exe descarga/UnirPDF.exe

git add -A
git commit -q -m "${MENSAJE:-$NOMBRE}" -m "${PIE:-}"
git push -q origin main
H=$(git rev-parse HEAD)

SHA=$(sha256sum descarga/UnirPDF.exe | cut -d' ' -f1)
TAM=$(stat -c %s descarga/UnirPDF.exe)
cat > descarga/version.json <<JSON
{
  "version": "$NUM",
  "nombre": "$NOMBRE",
  "url": "https://raw.githubusercontent.com/$REPO/$H/descarga/UnirPDF.exe",
  "sha256": "$SHA",
  "tamano": $TAM
}
JSON
git add descarga/version.json
git commit -q -m "Anunciar $NOMBRE" -m "${PIE:-}"
git push -q origin main

echo "Publicado. Descarga directa:"
echo "https://github.com/$REPO/raw/$H/descarga/UnirPDF.exe"
