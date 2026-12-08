# Esquema

[Español (predeterminado)](README.md) · English

Esquema is a terminal SQL client written in Go for **SQL Server, MySQL, and PostgreSQL**. I built it for my own workflow: I work mainly on Linux and need the same tool on Windows to find objects, review and edit routines, run queries, and explore results without leaving the terminal.

It is not meant to be a universal client or to replace every database administration tool. It focuses on the features I use and can maintain.

## Main features

- Connection profiles organized by folder, favorites, and environment.
- Catalog of tables, views, procedures, and functions.
- Real Neovim editor embedded in the SQL pane, isolated from your personal configuration, with SQL tabs and files.
- Parameterized calls and editing for procedures and functions, depending on the database engine.
- IntelliSense based on the dialect, catalog, and simple SQL references.
- Cancelable execution with multiple result sets and incremental fetching.
- Safe copying, cell inspection, and CSV or JSON exports.
- Themes, configurable shortcuts, and optional local history.

## Platforms

Linux and Windows are the primary platforms. Go builds the project for both, and automation also produces macOS binaries as an additional build target. This does not mean every feature has been tested live on every system: the terminal, clipboard, credential store, session dependencies, network, and available servers also affect runtime behavior.

## Installation and usage

Install the published version with `go install github.com/dcaceresc/esquema/cmd/esquema@v0.2.1` and run `esquema`. Your existing profiles, credentials, history, and drafts remain available.

Requires **Neovim 0.11 or later** (`nvim` on `PATH`). Building from source requires **Go 1.24 or later**. Esquema keeps its connections and results panes; each SQL tab runs an isolated Neovim session.

From the repository root:

```sh
go install ./cmd/esquema
esquema
```

The [installation guide](INSTRUCTIONS.en.md#recommended-installation) explains how to install a published version and configure `PATH` on Linux and Windows.
