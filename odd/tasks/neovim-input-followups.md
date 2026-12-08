# Seguimiento de entrada: rueda, portapapeles y Ctrl+.

Correcciones posteriores al editor Neovim embebido. Cada tarea se reprodujo con una prueba real antes de corregirse.

## Specs

S1. Rueda del ratón durante una selección (L1). Texto literal: "si trato de seleccionar no puedo hacerlo con la rueda del raton si trato de seleccionar y ocupar la rueda del raton se pierde la seleccion". Requisito: la rueda no pierde la selección en curso.

S2. Copiar en una pestaña y pegar en otra (L1). Texto literal: "se selecciono y trato de copiar y abro otra pestaña y trato de pegar no funciona". Requisito: copiar con `y` en una pestaña y pegar con `p` o Ctrl+V en otra pestaña funciona.

S3. Ctrl+. muestra un mensaje equivocado (L1, aclarado en L2). Texto literal: "tambien si hago control . en un sp me dice comandos ex desactivados". Requisito: Ctrl+. llega a la definición; si el terminal no puede entregar Ctrl+., debe existir un camino alternativo que sí funcione.

S4. Los S1-S3 conservan el fail-closed ya existente: una selección por bloques no ejecuta ni guarda, y ninguna corrección debilita pruebas.

## Tasks

T1 | S1 | done | parent + writer: la rueda se clasifica por su botón crudo antes de la acción de tview; prueba real de arrastre más rueda con botón pulsado | commit: pending
T2 | S2 | done | parent + writer: puente `TextYankPost` al portapapeles del sistema y siembra del registro sin nombre al activar cada pestaña | commit: pending
T3 | S3 | done | parent + writer: Ctrl+. acepta cualquier máscara con ModCtrl, alias `gd` en modo Normal por canal propio y refuerzo del WaitGroup | commit: pending

## Log

L1. Reporte del usuario, verbatim: "tengo varios errores mas por ejemplo si trato de seleccionar no puedo hacerlo con la rueda del raton si trato de seleccionar y ocupar la rueda del raton se pierde la seleccion, se selecciono y trato de copiar y abro otra pestaña y trato de pegar no funciona tambien si hago control . en un sp me dice comandos ex desactivados".

L2. Aclaraciones del usuario: la rueda hace que "desaparece el resaltado y el modo"; copia con `y` y pega con `p` además de Ctrl+V; y "en el editor escribo el nombre de un procedimiento almacecinado y luego hago control . deberia ir directo al definicion".

L3. Trabajo previo verificado en esta sesión: el arrastre con ratón ya no abre selección por bloques y el aviso por bloque aparece solo al ejecutar o guardar.

L4. Evidencia S1: con `nvim_input_mouse("wheel", ...)` la selección Visual se conserva con modificadores "", "A" y "C", y la simulación completa de la interfaz también la conservaba, así que el defecto estaba en la clasificación del evento. `Area.MouseHandler` clasificaba solo por la acción de tview; un terminal que informa la rueda junto al botón pulsado produce MouseLeftDown, que en Neovim termina el modo Visual. RED reproducido con un evento WheelDown|Button1 forzado a MouseLeftDown (mode "NORMAL", selección vacía); GREEN tras clasificar por `event.Buttons()`.

L5. Evidencia S2: `has('clipboard') = 0` y `vim.o.clipboard` vacío en el Neovim instalado, y cada pestaña es un hijo aislado. Un autocmd `TextYankPost` notifica el texto copiado a Go, que lo escribe en el portapapeles del sistema; al activar una sesión se siembra el registro sin nombre desde el portapapeles. RED: el yank no llegaba al escritor y una pestaña nueva no podía pegar; GREEN con prueba real de dos pestañas.

L6. Evidencia S3: el atajo solo aceptaba `'.'` con exactamente ModCtrl; el aviso de comandos Ex solo dispara con `':'`. Conclusión: cuando el terminal colapsa Ctrl+. en `:`, la información no llega y no puede recuperarse. Se acepta cualquier máscara con ModCtrl y se añadió el alias `gd` en modo Normal con su propio canal RPC; revisión del padre: el escritor había multiplexado `gd` en el evento de portapapeles con un regtype centinela y se separó en `esquema_gd` + `Session.OnGoDefinition` + `Editor.OnGoDefinition`. También se eliminó el `u.wg.Add` desde el hilo RPC reencolándolo en el hilo de la interfaz.

L7. Verificación: `go build ./...`, `go vet ./...` y `go test ./... -count=1` en verde; `-race` en nvim, editor y ui sin hallazgos. Sin commits ni staging.
