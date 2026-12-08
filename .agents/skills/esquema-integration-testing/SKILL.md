---
name: esquema-integration-testing
description: "Diseñar o ejecutar pruebas de integración Esquema con motores reales, Neovim, terminal y compatibilidad Windows/Linux."
---

# esquema-integration-testing

- Lee AGENTS.md, go.mod, scripts, CI y pruebas existentes; reutiliza infraestructura y convenciones. No añadas dependencias sin justificar.
- Separa pruebas unitarias deterministas de integración opt-in. Usa instancias desechables de SQL Server, MySQL y PostgreSQL con versiones fijadas, credenciales de prueba y puertos locales. Nunca uses perfiles reales ni producción. No descargues imágenes o arranques servicios sin autorización cuando sea necesaria.
- Espera readiness con plazo; aísla fixtures y limpia únicamente recursos creados por la prueba. Usa contextos con timeout, evita sleeps arbitrarios y registra errores sin secretos.
- Cubre conexión, metadatos, parámetros, NULL, Unicode, múltiples resultados donde el motor lo soporte, streaming, cancelación, errores, desconexión y exportación. Verifica que la UI siga respondiendo y no acepte resultados obsoletos.
- Prueba Neovim aislado, foco, resize y cierre; usa SimulationScreen v2 para pruebas de terminal cuando proceda. VHS es evidencia visual complementaria, no reemplazo de asserts.
- Ejecuta go test ./..., go vet ./..., go build ./... y go test -race ./... cuando la plataforma lo permita. Distingue compilación cruzada de ejecución real. Informa comandos, resultados, skips y limitaciones; no declares pruebas no ejecutadas como exitosas.

## Entrega
Respeta AGENTS.md, conserva cambios ajenos y documenta validaciones realizadas y pendientes.
