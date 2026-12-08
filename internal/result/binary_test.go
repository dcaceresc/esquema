package result

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBinaryResultRoundTripThroughExportsAndCopy(t *testing.T) {
	s, err := New([]string{"binary", "empty_binary", "null", "empty_text"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	payload := []byte{0xde, 0xad, 0xbe, 0xef}
	if err := s.Append([]Cell{BinaryCell(payload), BinaryCell(nil), {Null: true}, {Text: ""}}); err != nil {
		t.Fatal(err)
	}
	row, err := s.Row(0)
	if err != nil || row[0].Binary == nil || !bytes.Equal(*row[0].Binary, payload) || row[1].Binary == nil || len(*row[1].Binary) != 0 || !row[2].Null || row[3].Null || row[3].Binary != nil {
		t.Fatalf("disk round trip: row=%#v err=%v", row, err)
	}
	var copied strings.Builder
	if err := s.WriteTSV(context.Background(), &copied, nil, false); err != nil || copied.String() != "0xdeadbeef\t0x\t\\N\t\n" {
		t.Fatalf("TSV=%q err=%v", copied.String(), err)
	}
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "data.csv")
	if err := s.Export(csvPath, "csv"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(records) != 2 || !slices.Equal(records[1], []string{"0xdeadbeef", "0x", `\N`, ""}) {
		t.Fatalf("CSV=%v err=%v", records, err)
	}
	jsonPath := filepath.Join(dir, "data.json")
	if err := s.Export(jsonPath, "json"); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var exported struct {
		Rows [][]json.RawMessage `json:"rows"`
	}
	if err := json.Unmarshal(data, &exported); err != nil || len(exported.Rows) != 1 || len(exported.Rows[0]) != 4 {
		t.Fatalf("JSON=%s err=%v", data, err)
	}
	for i, want := range []string{`{"base64":"3q2+7w=="}`, `{"base64":""}`, `null`, `""`} {
		if got := string(exported.Rows[0][i]); got != want {
			t.Errorf("JSON column %d = %s, want %s", i, got, want)
		}
	}
	xlsxPath := filepath.Join(dir, "data.xlsx")
	if err := s.ExportProjectionContext(context.Background(), xlsxPath, "xlsx", true, nil, 0, len(s.Columns)); err != nil {
		t.Fatal(err)
	}
	book, err := zip.OpenReader(xlsxPath)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	sheet, err := fs.ReadFile(&book.Reader, "xl/worksheets/sheet1.xml")
	if err != nil || !bytes.Contains(sheet, []byte(`>0xdeadbeef</t>`)) || !bytes.Contains(sheet, []byte(`>0x</t>`)) {
		t.Fatalf("XLSX=%s err=%v", sheet, err)
	}
}
