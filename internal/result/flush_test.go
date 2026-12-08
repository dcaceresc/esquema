package result

import (
	"errors"
	"io"
	"testing"
)

var errTestScratchWrite = errors.New("test scratch write failure")

type failingScratchWriter struct{}

func (failingScratchWriter) Write([]byte) (int, error) { return 0, errTestScratchWrite }

func TestFlushFailureKeepsPreviouslyReadableRows(t *testing.T) {
	s, err := New([]string{"value"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Append([]Cell{{Text: "first"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	s.writer.Reset(failingScratchWriter{})
	if err := s.Append([]Cell{{Text: "unreadable"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); !errors.Is(err, errTestScratchWrite) {
		t.Fatalf("flush error = %v", err)
	}
	if count := s.Count(); count != 1 {
		t.Fatalf("count = %d, want one readable row", count)
	}
	if row, err := s.Row(0); err != nil || row[0].Text != "first" {
		t.Fatalf("flushed row = %#v, err = %v", row, err)
	}
	if _, err := s.Row(1); !errors.Is(err, io.EOF) {
		t.Fatalf("row after readable prefix: %v", err)
	}
	if err := s.Append([]Cell{{Text: "third"}}); !errors.Is(err, errTestScratchWrite) {
		t.Fatalf("append after write failure: %v", err)
	}
}
