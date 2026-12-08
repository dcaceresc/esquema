# Esquema

Español (predeterminado) · [English](README.en.md)

Esquema es un cliente SQL de terminal escrito en Go para **SQL Server, MySQL y PostgreSQL**. Lo creé para mi flujo personal: trabajo principalmente en Linux y necesito usar la misma herramienta también en Windows para buscar objetos, revisar y editar rutinas, ejecutar consultas y explorar resultados sin salir de la terminal.

No pretende ser un cliente universal ni reemplazar todas las herramientas de administración de bases de datos. Su alcance prioriza las capacidades que uso y puedo mantener con claridad.

## Características principales

- Perfiles de conexión organizados por carpetas, favoritos y entorno.
- Catálogo de tablas, vistas, procedimientos y funciones.
- Editor Neovim real integrado en el panel SQL, aislado de la configuración personal, con pestañas y archivos SQL.
- Consulta y edición de definiciones de rutinas, con ejecución de SQL desde el editor.
- IntelliSense basado en el dialecto, el catálogo y las referencias simples del SQL.
- Ejecución cancelable con múltiples conjuntos de resultados y recepción incremental.
- Copia segura, inspección de celdas y exportación CSV o JSON.
- Temas, atajos configurables e historial local opcional.

## Plataformas

Linux y Windows son las plataformas principales. Go permite compilar el proyecto para ambas, y la automatización también genera binarios para macOS como destino adicional de compilación. Esto no implica que todas las funciones se hayan probado en vivo en cada sistema: el terminal, el portapapeles, el almacén de credenciales, las dependencias de la sesión, la red y los servidores disponibles también afectan la ejecución.

## Instalación y uso

Instala la versión publicada con `go install github.com/dcaceresc/esquema/cmd/esquema@v0.2.1` y ejecuta `esquema`. Tus perfiles, credenciales, historial y borradores existentes siguen disponibles.

Requiere **Neovim 0.11 o posterior** (`nvim` en `PATH`). Compilar desde el código fuente requiere **Go 1.24 o posterior**. Esquema conserva sus paneles de conexiones y resultados; cada pestaña SQL tiene una sesión Neovim aislada.

Desde la raíz del repositorio:

```sh
go install ./cmd/esquema
esquema
```

La [guía de instalación](INSTRUCTIONS.md#instalación-recomendada) explica cómo instalar una versión publicada y configurar el `PATH` en Linux y Windows.
