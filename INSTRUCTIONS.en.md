# Esquema instructions

[Español (predeterminado)](INSTRUCTIONS.md) · English

This guide explains how to install, configure, and use Esquema. The client is built around a personal workflow, primarily targets Linux and Windows, and supports SQL Server, MySQL, and PostgreSQL.

## Contents

- [Recommended installation](#recommended-installation)
- [Local automation](#local-automation)
- [First workflow](#first-workflow)
- [Editor and SQL files](#editor-and-sql-files)
- [Connections, profiles, and databases](#connections-profiles-and-databases)
- [Catalog, tables, and routines](#catalog-tables-and-routines)
- [Execution and confirmations](#execution-and-confirmations)
- [Results, copying, and export](#results-copying-and-export)
- [IntelliSense](#intellisense)
- [Interface, themes, and folders](#interface-themes-and-folders)
- [Shortcuts](#shortcuts)
- [Configuration and credentials](#configuration-and-credentials)
- [Error logging and history](#error-logging-and-history)
- [Scripts and engine-specific behavior](#scripts-and-engine-specific-behavior)
- [Testing](#testing)
- [Known limitations](#known-limitations)
- [Repository structure](#repository-structure)

## Recommended installation

Install Esquema once from the repository root, then run it from any directory. Go 1.24 or later is only needed to build or install from source. The installed binary does not require Go, but it does require **Neovim 0.11 or later**, available as `nvim` on `PATH`. Run `nvim --version` to check before starting Esquema.

```sh
go install ./cmd/esquema
esquema
```

Install the published version from any directory.

```sh
go install github.com/dcaceresc/esquema/cmd/esquema@v0.2.1
esquema --version
```

The version also appears in the bottom-right corner of Esquema.

`go install` writes the executable to `GOBIN` when set. Otherwise, it uses the `bin` subdirectory of the first `GOPATH` entry. Check the actual values in your environment with:

```sh
go env GOBIN
go env GOPATH
```

With the default user-level destination, installation does not require `sudo` or administrator permissions. If you set a different `GOBIN`, you need write access to that directory. Installation may replace an earlier copy of `esquema` at the same destination. The command does not add that directory to `PATH` or persist it automatically.

### Linux

The executable is named `esquema`. If the installation directory is not yet on `PATH`, this example locates `GOBIN` or the first `GOPATH` entry and adds the install directory for the current session only, without replacing your configuration or the rest of `PATH`:

```sh
gobin=$(go env GOBIN)
if [ -n "$gobin" ]; then
  install_dir=$gobin
else
  gopath=$(go env GOPATH)
  install_dir=${gopath%%:*}/bin
fi
case ":$PATH:" in
  *":$install_dir:"*) ;;
  *) export PATH="$install_dir:$PATH" ;;
esac
esquema --version
```

To keep it in future terminals, add a line with the actual directory, for example `export PATH="/actual/path/bin:$PATH"`, to your user shell startup file. Do not replace that file or modify the global system configuration.

In X11 graphical sessions, clipboard copying may require `xclip` or `xsel`. Storing credentials may require Secret Service and a session that exposes it.

### Windows

The installed executable is named `esquema.exe`, but you run it as `esquema`. Find the directory with `go env GOBIN` or, if it is empty, use `bin` under the first entry shown by `go env GOPATH`. Add that directory to your user `Path` in the Windows environment variable settings and reopen the terminal. You do not need to change the system `Path` or use administrator privileges.

Esquema uses the available Windows services for the clipboard and credential storage. Availability also depends on the session in which it runs.

### Use an existing binary without Go

You can also place a Esquema binary that matches your system and architecture exactly in a directory on `PATH`. You do not need Go to run it. The repository can produce those binaries, but this guide does not assume a public download is available.

To update a source installation, update your local copy of the repository however you prefer, then run `go install ./cmd/esquema` again from its root. Esquema does not download changes or update the repository automatically.

### Development alternatives

To run once from the repository root:

```sh
go run ./cmd/esquema
```

To build a local development binary:

```sh
go build ./cmd/esquema
```

These alternatives are useful during development, but not needed to start an installed copy. Esquema needs an interactive terminal; 120×35 or larger is recommended. Dialogs adapt to the available space and do not require an editor extension.

Go can build for different systems and architectures, but that alone does not guarantee all features work at runtime. Linux and Windows are the primary targets; macOS remains an additional build target. Practical compatibility also depends on the terminal, clipboard, credential store, session dependencies, drivers, network, and available database servers.

## Local automation

The repository's portable automation runs with Go and does not require PowerShell or Bash:

```sh
go run ./scripts build
go run ./scripts check
go run ./scripts check -integration
```

`build` generates binaries for Windows, Linux, and macOS, in that order, for both `amd64` and `arm64`, with CGO disabled. Outputs go to `dist/esquema-<system>-<architecture>`; only Windows binaries use the `.exe` suffix.

`check` runs `go test ./...` followed by `go vet ./...`. The `-integration` option adds tests for `internal/db`; use it only with disposable profiles and databases, never with real or production data.

These scripts set local Go caches under `.cache/build`, `.cache/go`, and `.cache/mod` only for their child processes. You can still run individual Go build and check commands manually.

## First workflow

1. Press **F2**, select a folder, and use **a** or **Add profile**.
2. Enter the database engine, server, database, and user. **Folder** is the profile's logical folder.
3. Enter the password in the masked field. **Test connection** checks the settings without saving the profile or password. During the test it changes to **Cancel test**, and the temporary connection closes when the test ends.
4. Save and select the profile. If you change the engine, server, effective port, or user of a profile with a stored credential, reenter the password before testing or saving.
5. Press **F4**, then **/**, to find a procedure, function, table, or view by matching text in its name, schema, or type. Separate terms with spaces (for example, `dbo procedure`). The picker also supports filtering by type.
6. **Enter** opens the object's definition.
7. Run the routine from the form. `[` and `]` switch between result sets, including output parameters and the return value when the engine provides them.
8. To edit a definition, focus the Editor with **Tab** or **Shift+Tab**, enter INSERT mode with `i`, make your edits, and return to NORMAL with **Esc**. **Space c A** shows the diff and exact SQL before applying it.

**Space c t** generates a procedure template. Review it and press **Space c A** to apply it. A successful application refreshes the catalog. If you save the file before applying it, the comparison still uses the definition read from the server as its baseline.

In the top bar, click a tab name to select it or its **×** to close it. The connection context stays on the right of the same row. When space is limited, the bar prioritizes the active tab and shortens text or hides other tabs without closing them.

For ad hoc queries, **Ctrl+N** or **Space b n** creates another tab with an independent connection. **F5** runs the selection or the entire document. Each tab runs only one statement at a time, while other tabs can work in parallel.

## Editor and SQL files

### Modes and selection

The SQL pane uses a **real Neovim process per tab**, started with `--embed --clean -i NONE -n`. It does not load or modify your personal LazyVim configuration or persist swap files, ShaDa, or undo history to disk. Neovim handles modes, movements, registers, and undo; Esquema handles connections, results, file actions, and execution.

Main controls:

- `i a I A o`: insert.
- **Esc**: return to NORMAL.
- `v`: start characterwise VISUAL selection.
- `V` (uppercase): select the entire logical line, including its line break if present; `j` and `k` extend the selection by lines.
- `gg`: go to the start of the file; `G`: go to the end. `ggVG` selects the whole file.
- `hjkl`, `w b`, `0 $`: move the cursor.
- `yy` and `dd`: yank or cut a line.
- `y` and `d`: yank or cut the selection and return to NORMAL.
- `x`: delete; `p`: paste; `u`: undo.
- **Ctrl+R** in NORMAL: redo.
- `/`: search with wraparound.

Selection follows native Neovim behavior: `v` includes the current character and `V` selects whole lines. `y` writes to the system clipboard and returns to NORMAL; Ctrl+C copies the selection to the clipboard without changing the mode or selection. Use Ctrl+S and Ctrl+Shift+S to save through Esquema: the Neovim buffer is temporary and has no path of its own.

Each SQL tab is an isolated Neovim without shared registers. Copying with `y` writes the system clipboard, and activating a tab seeds its unnamed register from that clipboard: `p` and Ctrl+V paste what another tab copied.

Go to definition has three paths: Ctrl+., `gd` in NORMAL mode, and Space s j. Use `gd` when your terminal cannot distinguish Ctrl+.: some terminals and keyboard layouts deliver Ctrl+. as `:`, and Esquema can then only show the Ex commands disabled notice.

In Windows Terminal, the updated backend uses bracketed paste. When the terminal intercepts Ctrl+V, the paste arrives as literal text rather than Vim commands and does not enter INSERT from NORMAL. When Ctrl+V reaches Neovim as a regular keystroke, it retains its native visual block selection behavior. SQL execution does not support block selections: executing or saving with one shows a warning and does not run the document or overwrite the file.

Esquema's global shortcuts (F1–F5, Ctrl+S, Ctrl+Shift+S, Ctrl+O, Ctrl+C, Ctrl+N, Ctrl+J, Ctrl+K, Alt+Z) take precedence. With the editor in NORMAL mode, Space opens the hierarchical menu. Press the group and action keys, or Esc to close it. In INSERT, Space still types a space. F11 and Ctrl+P no longer open actions; Ctrl+P keeps its native and IntelliSense navigation behavior. Neovim interprets other editor commands. The session is isolated from your configuration, but the embedded editor is not a sandbox.

Keystrokes, paste, and mouse input are processed in order per tab. You can switch tabs while Neovim is responding. Pressing **F5** or **Ctrl+S** while editing waits until that tab’s text is confirmed. Pending keyboard actions that depend on focus, such as F5, are discarded if you switch tabs or open another dialog.

If `nvim` is missing, startup fails with an error rather than silently falling back to the emulated editor. If a tab’s process exits, focus its editor and press **Space c r** to start Neovim again in that tab with the last synchronized SQL and cursor position. Recovery starts in NORMAL mode with fresh undo history. Saving and execution from that editor stay blocked until recovery. On normal exit, Esquema can preserve the last synchronized draft even if Neovim has exited. Text-loading errors do not change the file path or saved state.

**Alt+Z** toggles visual line wrapping without changing the contents. The bottom bar shows the editor mode and, after a query starts, the execution time. Notices appear beside the editor mode without replacing the shortcut hints. The command palette can show or hide line numbers. These preferences are saved and apply to all tabs.

Highlighting distinguishes reserved words, strings, and numbers. Identifier delimiters are not highlighted as strings. Rendering respects the selection and line wrapping without changing SQL or undo history.

The embedded editor does not open the Ex command line with `:`. In INSERT mode, `:` is typed normally; searching with `/` or `?` still works. Use **F1** for help, **Space b d** to close the tab, and **Space q** to quit.

### Selection and execution

**F5** runs the selected text, or the entire document if there is no selection. Commenting and copying do not run SQL.

Neovim toggles SQL line comments with `--`: in NORMAL mode, `gcc` acts on the current line and `gc` followed by a motion acts on a range (for example, `gcj` includes the next line). In VISUAL mode, select text and press `gc` to toggle comments on the selected lines. Press `u` in NORMAL to undo.

To toggle comments across the entire document, select all lines with `ggVG` and press `gc`.

Commented lines are dimmed, except for markers inside strings or dollar-quoted bodies. The color is visual only.

### Opening, saving, and confirming changes

When you open a SQL file, Windows CRLF line breaks appear as normal line breaks without `^M`. Saving preserves CRLF if the file used it consistently; files with mixed LF and CRLF are saved with LF.

**Ctrl+O** or **Space f e** opens the built-in browser. **Enter** opens a folder or file, `[..]` goes up one level, Tab and Shift+Tab move between fields, and **Esc** cancels. All files are shown to support scripts without a `.sql` extension. You can open files up to 8 MiB; if opening fails, the current document is preserved.

**Ctrl+Shift+S** opens **Save SQL as / Guardar SQL como** if the terminal can distinguish the shortcut. Some terminals may report it as **Ctrl+S** instead, in which case Esquema saves normally. **Ctrl+S** saves directly when the file already has a path and opens the save dialog otherwise.

Manual saves write and sync a temporary file in the same directory before replacing the destination. The interface remains available while writing, and edits made after the saved snapshot remain unsaved.

The dialog asks before overwriting another file. Each successful save remembers the folder for the session: the next Save As starts there and keeps the tab's file name, or suggests `query.sql` for a new tab. The folder is not retained between sessions. If it no longer exists, Esquema uses the current file's folder or the working directory. The dialog does not create folders.

Closing a tab, replacing SQL, or opening a template asks for confirmation when there are unsaved changes. On a normal exit with **Space q**, Esquema saves tabs, drafts, and the active tab in `<config>.workspace.json` by default. That file sits next to the configuration and may contain sensitive SQL. Use **Save** to write `.sql` files.

Press **Space u** to open **Settings** full screen. Wide terminals show the categories alongside the controls. On narrow terminals, **Enter** opens the selected category. Use **↑/↓** to switch categories, **Tab** to move through the controls, and **Esc** to return to the category list. **Save** or **Ctrl+S** applies changes across categories. **Cancel** or **Esc** from the category list discards them and returns to the editor.

Under **Session and drafts**, enable **Recover drafts after a crash** and select **Save** to update the same cache in the background. Esquema groups changes synchronized with the editor for two seconds before writing. After a crash, it restores the most recent completed copy. This option is off by default. Use **Ctrl+S** from the editor to save the `.sql` file.

Turn off **Restore tabs and drafts at startup** to prevent future cache reads and writes and disable automatic recovery. Esquema asks for confirmation before quitting with unsaved drafts. Existing copies remain until they are replaced or deleted.

### Copying SQL

With the editor focused, select text and press **Ctrl+C** to copy it literally to the system clipboard, preserving Unicode and line breaks. This adds no headers, TSV formatting, or spreadsheet protection. It does not modify the document, selection, history, or saved state, or run any SQL.

With no selection, Esquema shows a notice and does not overwrite the clipboard. A NUL character is represented as `\0` only in the copied text and triggers a notice. Errors appear in the status bar. Copying runs outside the UI loop, and another SQL copy cannot start while one is active.

Clipboard access requires a backend compatible with your system and graphical or terminal session. X11-based sessions may require `xclip` or `xsel`.

## Connections, profiles, and databases

### Profiles and connection testing

Profiles contain the engine, server, port, database, user, environment, logical folder, and encryption settings. The form shows the engine's default port. When you change engines, it updates the port if the field was empty or still held the previous default; it retains a custom port. A port of `0` uses 1433, 3306, or 5432, depending on the engine.

**Test connection** does not save changes. You can cancel the test, and it always closes its temporary connection. When editing the name, folder, or database, leaving the password empty keeps the stored credential. Changing the effective endpoint requires reentering the password so it cannot be reused with a different destination.

### Optional database

A profile can leave **Database** empty. On connection, the browser shows the databases available to that user. **Enter** selects a database and loads its objects; **F3** or **Space d b** lets you change it later.

The selection belongs to the tab and does not change the profile. Each switch opens a new connection, retains the SQL, and clears the previous database's results and metadata. If the new connection fails, the previous session remains active. Transaction state is not carried between connections.

You cannot run SQL or apply definitions until you select a database. SQL Server uses `master` to list databases, PostgreSQL needs an initial connection to `postgres`, and MySQL can connect without a database. The user needs access to the initial database and permission to list available databases. Otherwise, configure an explicit database.

### Folders and favorites

**F2** organizes profiles into logical folders, initially DEV, QA, and PROD. They support subfolders such as `DEV/Ventas`; they are not filesystem directories. Profiles without a folder stay at the root.

With focus on the tree:

| Key | Action |
| --- | --- |
| Enter | Connect or expand/collapse a folder (no ←/→ or Space shortcuts) |
| a | Add a profile to the selected folder |
| n | Create a folder or subfolder |
| e | Edit the selected profile or folder |
| r | Open the same folder editor |
| d | Delete a folder without connections and its empty subfolders |
| / | Search by name, folder, engine, server, or database |
| Tab / Shift+Tab | Move between search, tree, and buttons |

Use **Name**, **Parent group**, and **Color** to create or edit a folder. Choose **(Root)** for a top-level folder. Renaming or moving a folder keeps its descendants and open connections. **Default** keeps the theme accent in the tree and the orange-red workspace indicator for PROD unless a folder has an explicit color. In the workspace, the nearest configured folder color wins. Color does not affect execution confirmations: the production policy still uses the top-level folder name, so moving a connection into or out of PROD can change whether it prompts.

To move a profile, change **Folder**; clear it to move the profile back to the root. Profiles can have the same name in different folders. Moving or renaming preserves credential references, and folder placement never changes the actual database of a session.

Press `f` or use **★ Favorite** to toggle a profile's favorite status. Favorites appear in a section at the top, stay in their original folders, and persist between sessions.

## Catalog, tables, and routines

The catalog groups objects by schema and type. Search matches name, schema, and type and is retained per tab. The command palette can switch to a flat list, insert a name with engine-specific quoting, generate a `SELECT` for a table or view. A generated `SELECT` does not run automatically.

### Tables

**Space c T** asks for a name and prepares a `CREATE TABLE` without running it. It includes an autogenerated `id` primary key and a `name` column, adapted to the engine. It uses `dbo` in SQL Server, `public` in PostgreSQL, and the selected database in MySQL. It requires a connection and, for MySQL, an active database.

Click a table or press **Enter** to inspect a `CREATE TABLE` definition. MySQL uses `SHOW CREATE TABLE`; SQL Server and PostgreSQL reconstruct columns, constraints, and indexes from visible metadata.

These definitions are not backups or complete migrations: they omit permissions, triggers, and some physical options. PostgreSQL does not reconstruct partitioned, inherited, or foreign tables. SQL Server does not reconstruct special options such as system-versioned temporal tables, columnstore indexes, or partitioning. **Apply definition** does not modify tables; do not run the `CREATE TABLE` against an existing table.

Generated `SELECT` statements do not add a fixed limit. They use incremental fetching and respect the engine's schema and quoting rules.

### Procedures and functions

Write the call in the editor and run it with **F5**. For stored procedures, use `EXEC` in SQL Server or `CALL` in MySQL and PostgreSQL. You can call functions from a `SELECT` query. Press **Enter** in the catalog to inspect a definition, or use **Space c t** to prepare a new routine.

**Space c A** lets you review the diff and exact SQL before applying a routine. SQL Server uses `ALTER` for opened objects. PostgreSQL uses `CREATE OR REPLACE`; changing input types can create another overload and leave the original in place. MySQL requires `DROP` and `CREATE`; the review warns that this is not atomic and that permissions may need to be restored. If `CREATE` fails, the editor keeps the code so you can fix it.

Refresh the catalog with **Space s r** to find newly created objects and clear the column cache when the schema changes.

## Execution and confirmations

### Commands and status

**F5** runs SQL and **Space x** requests cancellation of the active operation from Results or the NORMAL editor. The top bar shows the server and effective database of the reserved connection. Esquema checks the context after the script ends, including after statement errors. A database or schema change invalidates previous metadata. Use **Space s r** to refresh the catalog. The Results heading indicates when an error or cancellation leaves partial rows, or when the results belong to earlier SQL.

- **Outcome unknown.** Check the server for any effects before retrying the statement. When the engine reports the transaction state, it appears in **Messages**.
- **Session lost.** Press **F2** to open a new connection. The transaction, temporary tables, and session variables belonged to the lost connection. When you reconnect to the same profile, server, and configured database, Esquema keeps received rows and labels them **Previous session**. Check the query outcome before running it again with **F5**.

The command palette offers **Execution confirmations**:

- Disabled (the default).
- Confirm likely writes in PROD sessions. Choose **Environment** in the connection profile. **From folder** preserves the previous behavior. The environment is set when connecting.
- Confirm every F5 execution.

Confirmation shows the initial destination. A script can change the context during execution. If the top bar shows an open or failed transaction, use the engine commands to end it. MySQL transaction state remains unknown.

Write detection is heuristic. It does not guarantee safety, read-only execution, or detection of every side effect. Always review the SQL and the account's permissions.

### Incremental fetching

Rows are fetched continuously without scrolling to request more. While the query is running, the grid stays on the first rows and shows the received-row count and elapsed time. **Space x** in Results requests that reading stop and keeps received rows. Once execution ends, you can browse, copy, sort, or export the results.

## Results, copying, and export

The grid, clipboard, CSV, and XLSX show binary values as hexadecimal with a `0x` prefix. An empty binary value appears as `0x`. JSON stores binary values as `{"base64":"…"}` objects and keeps empty binary, empty text, and `null` distinct.

Esquema keeps result rows and their index in temporary working files. Linux and macOS unlink the files when opened, and Windows marks them for deletion on handle close. The operating system releases them when the process exits, including after an abrupt exit. Saved exports persist at the paths you choose.

### Results tab

After an execution finishes, press **Space o** from the grid or **Space r o** from the NORMAL editor to open a dedicated tab. It contains all result sets from that execution, including partial rows from a canceled query. Search, sort, copy, and export work as they do in the SQL tab's grid.

The dedicated tab keeps those results if you rerun the query or close the source SQL tab. **Ctrl+J** and **Ctrl+K** switch tabs, and **Space d** closes the dedicated view. The results are released when you close the last tab that displays them or exit Esquema.

### Navigation and selection

In the results pane:

- Click a data cell to focus it. Press **Enter** to mark the focused cell, column, or row; clicking a column header or row number marks it too. **Ctrl+C** or **y** copies without headers or row numbers.
- `/` searches.
- `s` and `S` sort the column locally in ascending or descending order.
- `m` shows messages.
- `[` and `]` switch result sets.
- `e` opens export.

Sorting is lexicographic, puts `NULL` first in ascending order, and only affects rows already fetched. Export retains the original server order.

In SQL Server, `uniqueidentifier` values appear as readable GUIDs, including in routine results. Other binary columns are not treated as GUIDs just because they are 16 bytes long. An invalid binary length produces a read error rather than unreadable text.

### Safe and literal copying

| Key | Action |
| --- | --- |
| Ctrl+C / y | Copy the selected cell, row, or column |
| Y | Copy the selection or focused cell, row, or column, with headers |
| r / R | Copy the row without / with headers |
| c | Copy the cell |
| v | Start or clear a row selection |
| + / - | Widen or narrow the active column |

Press **Space** in the focused grid to open Results directly, or **Space r** from the NORMAL editor. In either menu, **Y** copies with headers, **h** copies only headers, and **v** toggles a full-row range. Use the grid arrow keys to extend the range.

Safe mode is the default. It prefixes `'` to text whose first significant character is `=`, `+`, `-`, or `@`, in both headers and values, to reduce formula execution when pasting into a spreadsheet. This also protects values such as `-42`. Use **Literal** only when you need the exact text and trust the data.

The transformation affects only the output. `NULL` is represented as `\N` and NUL as `\0`. Clipboard failures are reported without closing the application.

### Export and storage

Use **Shift+arrow keys** or drag to mark a rectangle. Press **`e`** to export: the default scope is **Selection** when a selection is active, or **Entire result** otherwise. When a selection is active, you can switch to the entire result before saving. Export follows the displayed order. Choose **Spreadsheet-safe CSV**, **Literal CSV**, **JSON**, or **Excel (.xlsx)**, regardless of the file extension. It then opens the same file browser used by Open and Save so you can choose a folder and file name. It remembers the last successful export folder even after a restart, without changing the folder used to save SQL. Export requires a new file, never overwrites an existing one, and removes partial output if canceled.

Both CSV modes exported from Results start with a UTF-8 byte order mark (BOM) so Excel can display accents and other special characters when opening the file directly. Safe CSV applies spreadsheet protection to headers and cells. Literal CSV preserves text and warns about untrusted data. Both use `\N` for SQL NULL and escape text beginning with `\` to distinguish NULL, an empty string, and literal `\N`.

JSON uses `{"columns":[...],"rows":[[...]]}`, preserves duplicate names, represents SQL NULL as `null`, and encodes other values as text.

Each result set is stored in a private temporary directory with an offset index. The grid loads pages of up to 128 rows. Changing queries, closing a tab, or exiting normally removes these files. A forced exit can leave `esquema-results-*` directories in the system temporary directory. Sorting keeps only indexes in memory, and export traverses the result set without loading it all at once.

## IntelliSense

On startup, Esquema shows its own welcome message in the status bar. If workspace saving is enabled and a workspace is available, Esquema restores its tabs as disconnected. In a new workspace, Esquema opens an empty SQL editor. Open other files with **Ctrl+O**.

With the cursor on a table, procedure, function, or view name, press **Ctrl+.** to open its definition in another tab connected to the same database. This does not run the editor SQL or change the original tab. Lookup uses the current database catalog; if a name matches in several schemas, use `schema.object`. If your terminal does not recognize **Ctrl+.**, use **Space s j** in NORMAL mode.

In INSERT mode, suggestions appear after a brief pause following two characters or a period. **Ctrl+Space** requests them immediately. The arrow keys or **Ctrl+N/P** move through the list. **Tab** or **Enter** accepts a suggestion, and **Esc** closes the list and returns to NORMAL.

Columns are cached after a successful load. If the metadata query fails, press **Ctrl+Space** to retry. Changing the connection or schema context, or refreshing the catalog, invalidates the cache.

Suggestions include dialect keywords, schemas, tables, views, and routines with their signatures. Without a connection, only SQL keywords are available. Objects and columns require a catalog. Esquema recognizes simple references and aliases in `FROM`, `JOIN`, `UPDATE`, and `INTO`, and fetches columns as needed.

In SQL Server, typing `EXEC procedimiento ` with a trailing space suggests named parameters. They are offered again after a comma. Typing `@` or a prefix filters the list, and accepting a suggestion inserts `@parametro = `. The list does not open automatically at an empty value after `=`. The procedure must be in the active catalog; refresh it with **Space s r**.

IntelliSense resolves aliases within the active statement and subquery. CTEs and derived tables suggest declared or projected columns. `*` and `alias.*` use metadata from their source tables. Computed expressions need an alias to appear by name. Suggestions do not execute SQL.

## Interface, themes, and folders

The top bar shows the environment, connection, database, and status. PROD stands out in text and color. In the split view, the editor uses two thirds of the available height and Results uses the remaining third. Small terminals show one pane at a time.

The Catalog starts closed. **F4** opens it and focuses the object list. **Space s o** opens it with focus on the search field. In the Catalog, **/** focuses search, **t** opens the type filter, and **Esc** from the object list closes the pane. **Enter** or **Esc** from search returns to the list.

**Tab** and **Shift+Tab** switch between Editor and Results while the Catalog is closed. When the Catalog is open, the cycle is Catalog → Editor → Results, and **Shift+Tab** goes backward. In INSERT mode, Tab keeps its editing or IntelliSense behavior.

**Space c m** toggles the full-screen editor and restores the split view with the previous Catalog state. **Tab**, **Shift+Tab**, and **F4** also restore the split view when changing panes.

In the footer, **F2** opens Connections and **F4** opens the Catalog. **F3** appears when connected and opens the database picker. You can also click these controls.

**F1** opens searchable, sectioned contextual help. Close the connection, theme, and database pickers by clicking outside them, pressing **Esc** or **Ctrl+C**, or switching panes. Canceling the theme picker reverts the preview.

### Themes

Under **Settings → Appearance**, choose a **Theme** to preview it across the interface and in the sample query. **Save** keeps the selected theme. Closing without saving restores the saved theme.

The connection (**F2**) and database (**F3**) pickers open with the list focused. Press **/** to filter; **Enter** picks the highlighted item. **Esc** from search clears the filter and returns to the list; from the list it closes the picker.

Themes include Tokyo Night, Rosé Pine, Nord, Gruvbox, Light, Classic, Dracula, Visual Studio Dark, Solarized Light, Catppuccin Mocha, and Everforest. A theme changes panes, the editor, results, forms, and dialogs without disconnecting or replacing SQL. The selection persists. The JSON field `theme` accepts `tokyo-night`, `rose-pine`, `nord`, `gruvbox`, `light`, `classic`, `dracula`, `visual-studio-dark`, `solarized-light`, `catppuccin-mocha`, or `everforest`; Dracula is the default when the field is missing, empty, or unknown.

The cursor shape tries to switch from a block in NORMAL and VISUAL to a bar in INSERT, depending on terminal support. The mode indicator and border remain visible. No icons or special font are required.

### Language

Esquema defaults to Spanish. Choose another language under **Settings → Appearance**. Technical messages from the database engine, SQL, identifiers, and values are not translated.

## Shortcuts

| Key | Action |
| --- | --- |
| F1 / F2 | Help / connections |
| F3 / Space d b | Select or change the database when connected |
| Space u | Full-screen Settings |
| F5 | Run |
| Space x in Results or the NORMAL editor | Cancel the active operation |
| F4 | Open Catalog |
| Space c m | Toggle full-screen editor |
| Tab / Shift+Tab | Next / previous open pane (except in the INSERT editor) |
| Space (editor in NORMAL) | Hierarchical action menu |
| Ctrl+Space | Open IntelliSense |
| Ctrl+. / Space s j in NORMAL | Open the definition of the object under the cursor in a new tab |
| Alt+Z | Toggle line wrapping |
| `gcc` / `gc` with a motion / `gc` in VISUAL | Toggle comments on the current line / range / selection |
| Ctrl+O / Ctrl+S / Ctrl+N | Open / save / new tab |
| Ctrl+Shift+S | Save as |
| Ctrl+C | Copy selected text or the highlighted result |
| Space b d | Close the current tab (confirm if there are unsaved changes) |
| Space q | Quit and preserve drafts |
| `Ctrl+J` / `Ctrl+K` or `Space b j` / `Space b k` | Previous / next tab (wraps at either end) |

### Space menu

With focus on the editor in NORMAL, press **Space**, the group key, and the action key. The WhichKey-style panel on the right shows the active key sequence and lists the next keys vertically. If the list does not fit, scroll with **↑** and **↓**. A **+** marks groups and unavailable actions appear dimmed. The editor keeps focus and the cursor stays in place. Keys are case-sensitive. Run an action or press **Esc** to close the panel. **Backspace** returns to the previous group. In INSERT, Space still types spaces. F11 and Ctrl+P do not open menus; Ctrl+P still navigates suggestions.

| Group | Actions after Space |
| --- | --- |
| `c` Editor | `m` full-screen editor · `h` history · `A` review and apply definition · `r` recover Neovim · `t` routine template · `T` table template |
| `r` Results | `o` open in another tab · `e` export · `y` copy · `Y` copy with headers · `h` copy headers · `v` toggle row range · `m` technical messages |
| `d` Connections | `c` profiles · `b` switch database · `d` disconnect |
| `s` Catalog | `o` find objects · `r` refresh · `d` view definition · `j` go to definition under the cursor · `i` insert name · `q` generate SELECT · `g` toggle grouped or flat view |
| `f` Files | `e` open · `s` save · `S` save as |
| `b` Tabs | `j` previous · `k` next · `n` new session · `d` close tab |
| `u` Settings | Opens the screen directly |
| Direct actions | `x` stop the active operation · `q` quit |

`keys` supports global aliases using tcell special key names, for example `"run": "Ctrl-E"` or `"apply": "F12"`. Supported actions are `run`, `connect`, `cancel`, `help`, `save`, `open`, `new`, `apply`, `refresh`, `theme`, `database`, and `complete`. F2, F3, and F4 are reserved for Connections, Database, and Catalog. F11 and Ctrl-P cannot be used as action aliases. Aliases take precedence and the remaining default shortcuts stay active.

## Configuration and credentials

The default configuration is located at:

```text
os.UserConfigDir()/sqlterm/config.json
```

Esquema keeps using the existing configuration path and system keyring service. Your profiles, saved passwords, history, and drafts remain available at the same paths.

To use a different file with the recommended installation:

```sh
esquema --config examples/config.json
```

The relative path `examples/config.json` works when running the command from the local repository. From another directory, provide an absolute path or a valid relative path to the file you want to use. The example contains local profiles; engines are identified as `sqlserver`, `mysql`, and `postgres`.

### Encryption and certificates

The form contains **Encrypt connection** and **Trust server certificate**. Encryption is enabled by default; trusting the certificate is a separate decision. JSON stores these settings as `encrypt` and `trust_server_certificate`.

If you see `x509: certificate signed by unknown authority`, the server presents a certificate issued by an authority that the system does not recognize:

- If you have verified that it is the expected server, you can enable **Trust server certificate** while keeping **Encrypt connection** enabled. The connection remains encrypted, but the certificate is not validated.
- To validate the certificate without enabling that option, install the appropriate certificate authority in the system trust store.

Esquema never enables certificate trust automatically. Edit the profile, check the endpoint, and reconnect. Trusting a certificate without validation reduces protection against impersonation.

### Credential store

Passwords are saved through the system credential store. The JSON contains a `credential_id`, not the password. Deleting a profile also removes its credential. If the store is unavailable, the application reports the error and does not save the password in plain text.

Credential store availability and configuration depend on the system and session. Some environments require a compatible service such as Secret Service. Older profiles remain supported, and existing files can still use `password_env`. Esquema excludes the variables configured in profiles through `password_env` from Neovim’s environment.

Connection errors redact the known password, even when it appears encoded in a URL or DSN. Changing the engine, server, effective port, or user invalidates the old association and requires reentering the password.

## Error logging and history

### Error log

Under **Settings → Local data**, **Error log** controls what goes into `sqlterm-errors.log` next to the selected configuration file, including when you use `--config`. You can also set it through `diagnostic_log`.

- `"summary"` (default) records the timestamp, operation, and error type.
- `"full"` adds the technical message and redacts known passwords and their encoded forms. The server can include SQL fragments or sensitive values in that message. Review the file before sharing it.
- `"off"` disables future writes to the log.

All three modes keep error messages visible on screen. The existing file keeps previous entries. You can remove it manually when you no longer need it.

### Optional history

History is disabled by default. Enable it in **Settings → Local data** or with **Space c h**. It is stored as `history.json` alongside profile data and retains at most 200 queries.

History can include sensitive literals entered in SQL. Updates replace the file atomically and are coordinated among processes that share the same path. Disabling history preserves existing entries. **Clear history** removes them. History operations are processed in the background in submission order. When writing the required history entry before F5 fails, Esquema keeps the previous results and skips the query.

## Scripts and engine-specific behavior

- SQL Server preserves the batch and recognizes `GO` and `GO n` (up to 1000) on standalone lines outside strings and comments.
- MySQL recognizes `DELIMITER` when creating routines. Applying a definition sends the full body without requiring the directive.
- PostgreSQL recognizes dollar-quoted bodies, nested comments, and `E''` strings.
- The statement splitter does not use a simple `strings.Split(";")`.

Transactions follow server rules. Use `BEGIN`, `COMMIT`, and `ROLLBACK` explicitly. Switching databases opens another connection and loses temporary state from the previous one. Writes are never retried automatically.

## Testing

Neovim tests use isolated processes and are skipped if `nvim` is not installed. CI installs Neovim on Linux and Windows before running the suite. Locally, `go test ./internal/nvim ./internal/editor ./internal/ui -count=1` covers the engine and its integration with `nvim` on `PATH`.

To check native transport in Windows Terminal, run `./scripts/verify-windows-terminal.ps1` from PowerShell and follow the prompts for pasting, keys, the mouse, and resizing. This is an optional interactive check. Automated parser tests do not replace that evidence or test actual console restoration.

For the usual checks:

```sh
go test ./...
go vet ./...
```

If your environment and dependencies support it, you can also use:

```sh
go test -race ./...
```

Integration tests are skipped unless disposable databases are configured. They create and remove procedures and tables with unique names: **do not use production servers or databases**.

Each engine is enabled through its own environment variables:

- `ESQUEMA_TEST_POSTGRES_PROFILE` and `ESQUEMA_TEST_POSTGRES_PASSWORD`.
- `ESQUEMA_TEST_SQLSERVER_PROFILE` and `ESQUEMA_TEST_SQLSERVER_PASSWORD`.
- `ESQUEMA_TEST_MYSQL_PROFILE` and `ESQUEMA_TEST_MYSQL_PASSWORD`.

Set `*_PROFILE` to a JSON object with the appropriate host, port, disposable database, user, and connection options. Set `*_PASSWORD` separately. Use your terminal's environment variable facilities and avoid storing credentials in the repository.

Repository automation runs Go tests in several environments and provides disposable services for all three engines. This verifies the build targets and automated workflow. It does not by itself establish compatibility with every terminal, credential store, native dependency, network, or existing server.

## Known limitations

- Esquema targets SQL Server, MySQL 8.0+, and PostgreSQL 14+.
- Automated integration uses specific versions. Other versions need real-world validation.
- Authentication uses a username and password.
- The connected user can see and work with only the objects their privileges allow. Encrypted definitions and definitions the user cannot access are shown as unavailable.
- The editor offers basic Vim modes, not a complete Neovim implementation.
- IntelliSense depends on the catalog and does not perform advanced semantic analysis or search inside all definitions.
- SQL compatibility depends on the dialect and server modes. The lexer does not adapt to `NO_BACKSLASH_ESCAPES` or `standard_conforming_strings=off`.
- PostgreSQL routine bodies must use dollar quoting or strings. Unquoted SQL `BEGIN ATOMIC` bodies must be applied as a complete definition with **Space c A**, not run as a document split into statements with F5.
- PostgreSQL materialized views have no dedicated editing workflow.
- Named SQL Server instances must be configured with their effective host and TCP port.
- Full compatibility with older SQL Server versions needs real-world validation, although signature generation does not depend on `STRING_AGG`.
- Grid data editing, designers, schema comparison, profiling, backup, and restore are outside the current scope.
- Clipboard, cursor, color, credential store, and other service availability depends on the environment.

## Repository structure

- `cmd/esquema`: entry point and flags.
- `internal/db`: adapters, metadata, scripts, and execution events.
- `internal/editor`: Vim controls over a tview buffer.
- `internal/ui`: panes, forms, and session coordination.
- `internal/result`: paged storage and export.
- `internal/config` and `internal/history`: local persistence.
- `examples`: example configuration files.
- `scripts`: build and check automation.
