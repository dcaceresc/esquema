# Instrucciones para agentes

## Idioma

- Escribe los mensajes de commit en español.
- Escribe los comentarios nuevos o modificados del código en español.
- No traduzcas identificadores, sentencias SQL ni textos de interfaz por esta regla.

## Implementación técnica

- Mantén todas las implementaciones técnicas en inglés: identificadores, nombres de archivos, APIs, pruebas y mensajes técnicos.
- Los mensajes de commit y los comentarios del código son las excepciones: deben estar en español.
- Conserva las traducciones de interfaz existentes.

## Organización de commits

- Separa los commits por funcionalidad.
- Incluye las pruebas y la documentación de cada funcionalidad en su mismo commit.
- Conserva los cambios ajenos y no los mezcles con el trabajo solicitado.

## Versionado y publicación

- Cada cambio que se integre en `master` aumenta la versión de Esquema respecto de la última etiqueta publicada. Mantén la versión mayor en `0`.
- Para una corrección o un cambio pequeño, aumenta el parche de `0.N.M` a `0.N.(M+1)`.
- Para una funcionalidad importante o un cambio grande, aumenta la versión menor y reinicia el parche. Por ejemplo, `0.2.1` pasa a `0.3.0`.
- Actualiza `Version` en `internal/ui/app.go` para que la interfaz y `esquema --version` usen el mismo valor.
- Después de integrar en `master`, publica una etiqueta Git `v0.N.M` sobre el commit integrado cuando se solicite la publicación. Conserva las etiquetas publicadas en sus commits originales.
- Comprueba la etiqueta con `go list -m github.com/dcaceresc/esquema@v0.N.M` y luego verifica con `go list -m github.com/dcaceresc/esquema@latest` que el proxy de Go devuelve la versión nueva.
