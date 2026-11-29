# Unir PDF (Beta 7.0.1)

Aplicación de escritorio para Windows (64 bits) que combina varios PDF e imágenes (JPG, PNG, TIFF, WEBP y BMP) en un solo PDF.
Un único `UnirPDF.exe` portable: no requiere instalación ni dependencias.

Interfaz con la paleta del icono: cabecera azul, lista y vista previa en tarjetas, filas con etiqueta de tipo
(PDF / JPG / PNG), carpeta y páginas, y botón principal **Unir PDF**.

## Uso
1. Abre `UnirPDF.exe`.
2. Añade PDF o imágenes (JPG, PNG, TIFF, WEBP, BMP) con **Añadir...**, una carpeta completa con **Agregar carpeta...** (se abre en el Escritorio), o arrastra archivos o carpetas a la ventana.
   Los PDF de una carpeta se añaden en orden natural (`doc2.pdf` antes que `doc10.pdf`).
3. Ordénalos **arrastrándolos con el ratón** dentro de la lista (una línea azul marca dónde caerá; Esc cancela), o con **Subir ▲ / Bajar ▼** y quita los que sobren con **Quitar**.
   Las imágenes se convierten a PDF automáticamente, sin pasos extra: cada foto ocupa una hoja A4
   (vertical u horizontal según la foto), centrada, y las fotos de móvil se enderezan según su orientación EXIF.
   Las zonas transparentes quedan en blanco. Los TIFF de varias páginas (típicos de escáner) dan una hoja por página.
   Con **Girar 90°** (o Ctrl+R / Ctrl+Shift+R) se gira el archivo seleccionado: imágenes y todas las páginas de un PDF.
4. Revisa a la derecha la **vista previa** del resultado: al elegir un archivo se muestra su primera página y con
   ◀ ▶ recorres página a página todo el documento final, pasando de un archivo al siguiente.
   Los archivos dañados o protegidos con contraseña se marcan con (!).
5. Pulsa **Unir PDF** y elige dónde guardar el resultado. El nombre propuesto depende de dónde están los archivos:
   - Si todos están dentro de una misma carpeta, se usa el nombre de la carpeta más específica que los contiene.
     Ej.: `Hospital Castro\Martin Paves Ibaceta\*.pdf` → `Martin Paves Ibaceta.pdf`
     (si vienen de varias subcarpetas de `Hospital Castro`, se usa `Hospital Castro.pdf`).
   - Si están sueltos (Escritorio, Descargas, Documentos, la raíz de un disco...) o en discos distintos → `PDF combinados.pdf`.
   - Si ya existe un archivo con ese nombre, se pregunta antes de reemplazarlo.

También puedes soltar varios PDF directamente sobre el icono del `.exe`.

## Atajos de teclado
| Atajo | Acción |
|---|---|
| Ctrl+O | Añadir archivos |
| Ctrl+Shift+O | Agregar carpeta |
| ↑ / ↓ | Moverse por la lista |
| Ctrl+↑ / Ctrl+↓ | Subir / bajar el archivo seleccionado |
| Ctrl+R / Ctrl+Shift+R | Girar el archivo seleccionado a la derecha / izquierda |
| Supr | Quitar el archivo seleccionado |
| Ctrl+Supr | Limpiar la lista (pide confirmación) |
| Re Pág / Av Pág | Página anterior / siguiente de la vista previa |
| Ctrl+Inicio / Ctrl+Fin | Primera / última página del resultado |
| Ctrl+S o Ctrl+U | Unir PDF |
| F1 | Ver los atajos |

## Actualizaciones
En la esquina inferior izquierda hay un indicador discreto (un punto de color con un texto corto):

- **Verde** "Actualizado": tienes la última versión (clic para volver a comprobar).
- **Amarillo** "Actualizar a Beta X": clic y la app descarga la nueva versión, comprueba su huella SHA-256,
  reemplaza el `.exe` y se reinicia sola conservando la lista de archivos.
- **Gris**: comprobando, o sin conexión (clic para reintentar).

La app consulta [`descarga/version.json`](descarga/version.json) al abrirse y cada 6 horas.
El actualizador es el módulo compartido [DrazerCode/Actualizador](https://github.com/DrazerCode/Actualizador).
Si el programa está en una carpeta protegida (p. ej. `C:\Program Files`), ofrece descargar la versión nueva con el navegador.

## Límites
No hay límite en el número de archivos. En pruebas se unieron 30, 100 y 500 PDF (2.733 páginas) en menos de 1 segundo,
y 30 PDF con imágenes (158 MB) en 0,4 s. El único límite práctico es la memoria RAM: se necesita aproximadamente
el doble del tamaño total de los PDF.

## Publicar una versión nueva
1. Sube `versionNum` y `version` en `main.go` (p. ej. `"7.1.0"` / `"Beta 7.1"`).
2. Ejecuta `./publicar.sh` (configurado en `actualizador.conf`). Pasa las pruebas, compila,
   sube el `.exe` y después `descarga/version.json`; las apps instaladas verán el aviso en
   amarillo (GitHub puede tardar hasta 5 minutos en mostrar el cambio).

## Compilar
Requiere Go 1.24+ (funciona desde Linux, macOS o Windows):

    go install github.com/tc-hib/go-winres@latest
    go-winres make --arch amd64          # incrusta manifiesto, icono y versión
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o UnirPDF.exe .

En Windows (PowerShell) define las variables con `$env:GOOS="windows"`, etc.

Para cambiar el icono, reemplaza `winres/icon.png` y vuelve a ejecutar `go-winres make`.

Tecnología: Go + [walk](https://github.com/lxn/walk) (interfaz nativa Win32) + [pdfcpu](https://github.com/pdfcpu/pdfcpu) (unión de PDF)
+ [PDFium](https://pdfium.googlesource.com/pdfium/) vía [go-pdfium](https://github.com/klippa-app/go-pdfium) en WebAssembly (vista previa).

La primera vez que se abre, la vista previa tarda unos segundos en estar lista; después arranca al instante
(se guarda una caché en `%LOCALAPPDATA%\UnirPDF`).

## Descarga
[Descargar UnirPDF.exe](https://github.com/DrazerCode/unir-pdf/raw/main/descarga/UnirPDF.exe)

---
APP desarrollada por TMO Martin Paves Ibaceta
