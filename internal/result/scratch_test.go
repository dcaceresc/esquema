package result

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestScratchFilesRetireAfterProcessExit(t *testing.T) {
	const child = "ESQUEMA_TEST_SCRATCH_CHILD"
	if os.Getenv(child) == "1" {
		store, err := New([]string{"value"})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Append([]Cell{{Text: "temporary sensitive row"}}); err != nil {
			t.Fatal(err)
		}
		if err := store.Flush(); err != nil {
			t.Fatal(err)
		}
		fmt.Println(store.dir)
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestScratchFilesRetireAfterProcessExit$")
	scratch := t.TempDir()
	p.Env = append(p.Environ(), child+"=1", "TMPDIR="+scratch, "TMP="+scratch, "TEMP="+scratch)
	stdin, err := p.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	stdout, err := p.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if p.ProcessState == nil {
			_ = p.Process.Kill()
			_ = p.Wait()
		}
	})
	reader := bufio.NewScanner(stdout)
	if !reader.Scan() || !strings.HasPrefix(reader.Text(), scratch) {
		t.Fatalf("child did not report its scratch directory: %q, %v", reader.Text(), reader.Err())
	}
	dir := reader.Text()
	if err := p.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = p.Wait()
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("scratch files survived abrupt exit: %v", files)
	}
}
