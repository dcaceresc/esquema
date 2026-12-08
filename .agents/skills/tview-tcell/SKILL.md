---
name: tview-tcell
description: "Implementar, revisar o depurar interfaces Esquema con tview/tcell, foco, teclado, tablas, renderizado y concurrencia."
---

# tview-tcell

- Lee AGENTS.md, go.mod y las implementaciones y pruebas relevantes antes de editar. Usa tview 0.42 y tcell/v2 según go.mod; no mezcles Bubble Tea ni tcell/v3.
- Mantén las operaciones de red, SQL y RPC fuera del bucle de eventos. Desde workers usa QueueUpdateDraw para mutar widgets mientras la aplicación esté activa; nunca lo llames desde callbacks del propio bucle (riesgo de deadlock). No mantengas locks al encolar; coordina el cierre para evitar workers bloqueados.
- Agrupa actualizaciones incrementales; limita memoria y frecuencia de redibujado. Descarta resultados obsoletos mediante identidad de consulta/pestaña.
- Conserva foco, selección, scroll, atajos, temas y traducciones. Escapa etiquetas tview en datos externos y neutraliza secuencias de control; mide ancho por celdas/graphemes, no bytes.
- Prueba foco, modal, resize, Unicode, cancelación y cierre; usa SimulationScreen de v2 si encaja con las pruebas existentes. Ejecuta pruebas con race detector donde sea compatible.
- Referencias: https://pkg.go.dev/github.com/rivo/tview y https://pkg.go.dev/github.com/gdamore/tcell/v2 .

## Entrega
Respeta AGENTS.md, conserva cambios ajenos y documenta validaciones realizadas y pendientes.
