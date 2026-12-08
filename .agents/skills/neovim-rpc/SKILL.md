---
name: neovim-rpc
description: "Implementar o depurar editor Neovim integrado, MessagePack RPC, buffers, pestañas, eventos y autocompletado SQL."
---

# neovim-rpc

- Lee AGENTS.md, go.mod y el código de sesiones existente. Respeta Neovim >=0.11 y go-client declarado; consulta documentación de la versión antes de usar métodos RPC.
- Conserva aislamiento de configuración personal y sesiones por pestaña. Gestiona propiedad de procesos, buffers, ventanas y archivos temporales; no mates procesos ajenos.
- No bloquees el bucle tview con RPC ni ejecutes llamadas síncronas desde callbacks RPC si pueden bloquear el lector. Coordina eventos mediante colas y descarta eventos de sesiones cerradas.
- Trata argumentos, rutas y SQL como datos; evita interpolarlos en comandos Ex o shell. Respeta rutas Windows/Linux y permisos de temporales; no registres contenido sensible.
- Respeta modos, foco, cambios sin guardar, orden de eventos, resize y cierre idempotente. Distingue índices de bytes de Neovim y columnas visuales Unicode.
- Prueba con dobles de RPC y Neovim real aislado cuando esté disponible; cubre cierre inesperado, reconexión si existe, dos pestañas, Unicode y cambios pendientes.
- Referencias: https://neovim.io/doc/user/api.html ; https://pkg.go.dev/github.com/neovim/go-client/nvim .

## Entrega
Respeta AGENTS.md, conserva cambios ajenos y documenta validaciones realizadas y pendientes.
