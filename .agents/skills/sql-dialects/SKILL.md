---
name: sql-dialects
description: "Implementar o revisar consultas internas, catálogo, IntelliSense, rutinas y ejecución SQL para SQL Server, MySQL y PostgreSQL."
---

# sql-dialects

- Lee AGENTS.md, go.mod y adaptadores existentes. Mantén diferencias por motor y evita imponer sintaxis de un dialecto a otro.
- Parametriza valores en consultas generadas por la aplicación: SQL Server @p1 o parámetros nombrados según driver, PostgreSQL $1, MySQL ?. Valida y escapa identificadores por dialecto; no son parámetros de valor. Conserva SQL escrito por el usuario sin reescrituras silenciosas.
- Distingue esquema, base de datos, catálogo, mayúsculas, rutinas sobrecargadas y permisos de metadatos. No asumas que ausencia de objetos implica inexistencia.
- Usa contextos cancelables, cierra rows, revisa Rows.Err y NextResultSet, conserva NULL frente a cadena vacía y tipos binarios/decimales. No reintentes automáticamente escrituras ni ejecutes consultas de producción para validar.
- IntelliSense debe tolerar SQL incompleto, comentarios, literales, alias y delimitadores específicos. No envíes credenciales ni SQL sensible a logs.
- Añade casos por motor con sqlmock y pruebas reales opt-in; verifica semántica de transacciones y cancelación según driver.
- Referencias: https://pkg.go.dev/database/sql ; https://learn.microsoft.com/sql/ ; https://dev.mysql.com/doc/ ; https://www.postgresql.org/docs/ .

## Entrega
Respeta AGENTS.md, conserva cambios ajenos y documenta validaciones realizadas y pendientes.
