module github.com/dcaceresc/esquema

go 1.24.0

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2
	github.com/atotto/clipboard v0.1.4
	github.com/gdamore/tcell/v2 v2.13.10
	github.com/go-sql-driver/mysql v1.8.1
	github.com/golang-sql/sqlexp v0.1.0
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.7.2
	github.com/microsoft/go-mssqldb v1.8.0
	github.com/neovim/go-client v1.2.1
	github.com/rivo/tview v0.42.0
	github.com/rivo/uniseg v0.4.7
	github.com/zalando/go-keyring v0.2.6
	golang.org/x/sys v0.38.0
)

require (
	al.essio.dev/pkg/shellescape v1.5.1 // indirect
	filippo.io/edwards25519 v1.1.0 // indirect
	github.com/danieljoos/wincred v1.2.2 // indirect
	github.com/gdamore/encoding v1.0.1 // indirect
	github.com/godbus/dbus/v5 v5.1.0 // indirect
	github.com/golang-sql/civil v0.0.0-20220223132316-b832511892a9 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/lucasb-eyer/go-colorful v1.3.0 // indirect
	golang.org/x/crypto v0.31.0 // indirect
	golang.org/x/sync v0.18.0 // indirect
	golang.org/x/term v0.37.0 // indirect
	golang.org/x/text v0.31.0 // indirect
)

retract (
	v0.3.0 // Sustituida por v0.2.0.
	v0.4.0 // Sustituida por v0.2.0.
	v0.4.2 // Etiqueta técnica que solo publica las retiradas.
)
