package main

import (
	"bufio"
	"context"
	"deskmagnet/internal/driveindex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

type object = map[string]any
type request struct {
	ID     json.RawMessage
	Method string
	Params struct {
		Name      string
		Arguments driveindex.Lookup
	}
}

func toolList() object {
	str := object{"type": "string"}
	num := object{"type": "integer", "minimum": 0}
	tool := func(name, desc string, props object, required []string) object {
		return object{"name": name, "description": desc, "inputSchema": object{"type": "object", "properties": props, "required": required, "additionalProperties": false}, "annotations": object{"readOnlyHint": true}}
	}
	return object{"tools": []object{
		tool("search", "Search the authorized snapshot. Offset up to 10000, limit up to 200. Prefix - for descending. Since is Unix seconds.", object{"query": str, "order": object{"enum": []string{"", "name", "-name", "size", "-size"}}, "kind": str, "offset": num, "limit": num, "filter": object{"type": "object", "properties": object{"minBytes": num, "maxBytes": num, "since": num, "path": str, "exclude": str, "regex": str, "fuzzy": object{"type": "boolean"}}}}, []string{}),
		tool("metadata", "Read current metadata for a relative path without reading its contents.", object{"file": str}, []string{"file"}),
	}}
}
func call(c *driveindex.Catalog, r request) (any, error) {
	switch r.Method {
	case "initialize":
		return object{"protocolVersion": "2025-06-18", "serverInfo": object{"name": "DeskMagnet", "version": "1.0"}, "capabilities": object{"tools": object{}}}, nil
	case "ping":
		return object{}, nil
	case "tools/list":
		return toolList(), nil
	case "tools/call":
		var v any
		var err error
		switch r.Params.Name {
		case "search":
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			items, n, e := c.Find(ctx, r.Params.Arguments)
			err = e
			v = object{"items": items, "total": n}
		case "metadata":
			v, err = c.Stat(r.Params.Arguments.File)
		default:
			return nil, errors.New("unknown tool")
		}
		if err != nil {
			v = err.Error()
		}
		data, _ := json.Marshal(v)
		return object{"content": []object{{"type": "text", "text": string(data)}}, "isError": err != nil}, nil
	}
	return nil, errors.New("unknown method")
}
func serve(c *driveindex.Catalog, in io.Reader, out io.Writer) {
	s := bufio.NewScanner(in)
	enc := json.NewEncoder(out)
	for s.Scan() {
		var r request
		err := json.Unmarshal(s.Bytes(), &r)
		if err == nil && len(r.ID) == 0 {
			continue
		}
		resp := object{"jsonrpc": "2.0", "id": r.ID}
		if err != nil {
			resp["error"] = object{"code": -32700, "message": "invalid JSON"}
		} else if v, e := call(c, r); e != nil {
			resp["error"] = object{"code": -32601, "message": e.Error()}
		} else {
			resp["result"] = v
		}
		if enc.Encode(resp) != nil {
			return
		}
	}
}
func main() {
	root := flag.String("root", "", "absolute authorized directory")
	flag.Parse()
	c, e := driveindex.OpenCatalog(*root)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	defer c.Close()
	serve(c, os.Stdin, os.Stdout)
}
