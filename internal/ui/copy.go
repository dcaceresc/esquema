package ui

import (
	"context"
	"fmt"
	"github.com/dcaceresc/esquema/internal/clipboardtext"
	"github.com/dcaceresc/esquema/internal/result"
	"strings"
)

func (u *UI) copyGridSelection() {
	if u.active().Busy {
		u.message(u.tr("Wait for results or use Space x in Results to stop receiving rows"))
		return
	}
	if scope, ok := u.explicitGridCopyScope(); ok {
		u.copyGridScope(scope, false, false)
		return
	}
	row, col := u.table.GetSelection()
	switch {
	case row > 0 && col > 0:
		u.copyResults("cell", false)
	case row == 0 && col > 0:
		u.copyResults("column", false)
	case col == 0 && row > 0:
		u.copyResults("row", false)
	default:
		u.message(u.tr("Select a result cell first"))
	}
}

func (u *UI) copyResults(scope string, headers bool) {
	u.copyResultsMode(scope, headers, false)
}

func (u *UI) copyResultsLiteral(scope string, headers bool) {
	u.copyResultsMode(scope, headers, true)
}

func (u *UI) copyResultsMode(scope string, headers, literal bool) {
	t := u.active()
	store := u.currentStore()
	if store == nil {
		u.message(u.tr("No results to copy"))
		return
	}
	if t.Busy {
		u.message(u.tr("Wait until execution finishes"))
		return
	}
	row, col := u.table.GetSelection()
	col--
	var rows []int
	if scope == "selection" {
		if t.CopyAnchor < 1 || row < 1 {
			u.message(u.tr("Press v in results to start a row selection"))
			return
		}
		for n := min(t.CopyAnchor, row) - 1; n < max(t.CopyAnchor, row); n++ {
			if n < 0 || n >= store.Count() {
				continue
			}
			id := n
			if len(t.Order) > 0 {
				id = t.Order[n]
			}
			rows = append(rows, id)
		}
	} else if scope != "all" && scope != "column" {
		if row < 1 || row > store.Count() {
			u.message(u.tr("Select a result cell first"))
			return
		}
		n := row - 1
		if len(t.Order) > 0 {
			if n >= len(t.Order) {
				u.message(u.tr("Select a result row first"))
				return
			}
			n = t.Order[n]
		}
		rows = []int{n}
	} else if t.Order != nil {
		rows = append([]int{}, t.Order...)
	}
	count := store.Count()
	if scope != "all" {
		count = len(rows)
	}
	u.task(t, "Copy results", func(ctx context.Context) (func(), error) {
		var text string
		if scope == "cell" || scope == "cell-header" {
			r, err := store.Row(rows[0])
			if err != nil {
				return nil, err
			}
			if col < 0 || col >= len(r) {
				return nil, fmt.Errorf("select a column first")
			}
			if scope == "cell-header" {
				var b strings.Builder
				if err = store.WriteCellWithHeader(ctx, &b, rows[0], col, !literal); err != nil {
					return nil, err
				}
				text = b.String()
			} else {
				text = r[col].DisplayText()
				if r[col].Null {
					text = `\N`
				} else if !literal {
					text = result.SpreadsheetSafeText(text)
				}
			}
		} else {
			var b strings.Builder
			write := store.WriteSpreadsheetTSV
			if literal {
				write = store.WriteTSV
			}
			var err error
			if scope == "column" {
				err = store.WriteSpreadsheetColumn(ctx, &b, rows, col)
			} else {
				err = write(ctx, &b, rows, headers)
			}
			if err != nil {
				return nil, err
			}
			text = b.String()
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		escaped, err := clipboardtext.Write(u.writeClipboard, text)
		if err != nil {
			return nil, fmt.Errorf("clipboard: %w", err)
		}
		return func() {
			t.Status = fmt.Sprintf(u.tr("Copied %d rows to clipboard"), count)
			if scope == "cell" {
				t.Status = u.tr("Copied 1 cell to clipboard")
			}
			if scope == "cell-header" {
				t.Status = u.tr("Copied 1 cell with header to clipboard")
			}
			if escaped {
				t.Status += ` (NUL escaped as \0)`
			}
		}, nil
	})
}
