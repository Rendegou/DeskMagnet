package main

import (
	"deskmagnet/internal/driveindex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStdio(t *testing.T) {
	d := t.TempDir()
	if e := os.WriteFile(filepath.Join(d, "test.txt"), []byte("secretBody"), 0600); e != nil {
		t.Fatal(e)
	}
	c, e := driveindex.OpenCatalog(d)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	var out strings.Builder
	serve(c, strings.NewReader(`{"id":1,"method":"initialize"}
{"method":"notifications/initialized"}
{"id":2,"method":"tools/list"}
{"id":3,"method":"tools/call","params":{"name":"search","arguments":{"query":"test"}}}
{"id":4,"method":"tools/call","params":{"name":"metadata","arguments":{"file":"../outside"}}}
`), &out)
	if strings.Count(out.String(), "\n") != 4 || strings.Contains(out.String(), "secretBody") || !strings.Contains(out.String(), "test.txt") || !strings.Contains(out.String(), `"isError":true`) {
		t.Fatal(out.String())
	}
}
