package nativeui

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"deskmagnet/internal/desktop"
	"deskmagnet/internal/search"
)

// Only arithmetic nodes are accepted. No calls, variables or external evaluation.
func calculate(input string) (string, bool) {
	if len(input) > 256 {
		return "", false
	}
	expr, e := parser.ParseExpr(strings.TrimSpace(input))
	if e != nil {
		return "", false
	}
	var value func(ast.Expr) float64
	value = func(expr ast.Expr) float64 {
		switch x := expr.(type) {
		case *ast.ParenExpr:
			return value(x.X)
		case *ast.BasicLit:
			if x.Kind == token.INT || x.Kind == token.FLOAT {
				if n, e := strconv.ParseFloat(x.Value, 64); e == nil {
					return n
				}
			}
		case *ast.UnaryExpr:
			switch x.Op {
			case token.SUB:
				return -value(x.X)
			case token.ADD:
				return value(x.X)
			}
		case *ast.BinaryExpr:
			a, b := value(x.X), value(x.Y)
			if math.IsInf(a, 0) || math.IsInf(b, 0) {
				return math.NaN()
			}
			switch x.Op {
			case token.ADD:
				return a + b
			case token.SUB:
				return a - b
			case token.MUL:
				return a * b
			case token.QUO:
				return a / b
			case token.REM:
				return math.Mod(a, b)
			}
		}
		return math.NaN()
	}
	n := value(expr)
	if math.IsInf(n, 0) || math.IsNaN(n) {
		return "", false
	}
	return strconv.FormatFloat(n, 'g', 15, 64), true
}

var systemCommands = []struct{ id, label string }{
	{"pc_open", "打开此电脑"}, {"pc_terminal", "打开终端"}, {"pc_taskmgr", "任务管理器"}, {"pc_control", "控制面板"}, {"pc_storage", "存储空间管理"}, {"exp_open", "打开资源管理器"}, {"exp_downloads", "下载文件夹"}, {"exp_documents", "文档文件夹"}, {"exp_pictures", "图片文件夹"}, {"exp_desktop", "桌面原始目录"}, {"bin_open", "打开回收站"},
}

func (c *Controller) specialResults(q string) ([]search.SearchResult, bool) {
	q = strings.TrimSpace(q)
	if strings.HasPrefix(q, "=") {
		v, ok := calculate(q[1:])
		if !ok {
			return nil, true
		}
		return []search.SearchResult{{DesktopItem: desktop.DesktopItem{ID: "calc:" + v, Name: v, Path: c.tPeek("按回车复制结果"), Category: "calc", Kind: desktop.KindFile, Ext: "="}}}, true
	}
	if strings.HasPrefix(q, ">") {
		needle := strings.ToLower(strings.TrimSpace(q[1:]))
		var out []search.SearchResult
		for _, op := range systemCommands {
			if strings.Contains(strings.ToLower(op.label+" "+tr("en", op.label)+" "+op.id), needle) {
				out = append(out, search.SearchResult{DesktopItem: desktop.DesktopItem{ID: op.id, Name: c.tPeek(op.label), Path: c.tPeek("系统工具"), Category: "system", Kind: desktop.KindFile, Ext: ">"}})
			}
		}
		return out, true
	}
	return nil, false
}
func virtualResult(cat string) bool { return cat == "system" || cat == "calc" }

type queryOptions struct {
	text, ext, drive                    string
	typ                                 ResultType
	recent, today, custom, explicitType bool
}

func parseOptions(q string, typ ResultType) queryOptions {
	o := queryOptions{typ: typ}
	var words []string
	for _, word := range strings.Fields(q) {
		v := strings.ToLower(word)
		switch {
		case v == "type:app" || v == "type:file" || v == "type:folder":
			o.typ = ResultType(v[5:])
			o.explicitType = true
		case strings.HasPrefix(v, "ext:") && len(v) > 4:
			o.ext = strings.TrimPrefix(v[4:], ".")

		case len(v) == 2 && v[1] == ':' && v[0] >= 'a' && v[0] <= 'z':
			o.drive = strings.ToUpper(v[:1])
		case v == "recent:":
			o.recent = true
		case v == "今天" || v == "today:":
			o.today = true
		default:
			words = append(words, word)
			continue
		}
		o.custom = true
	}
	if o.ext != "" && !o.explicitType {
		o.typ = ResultTypeFile
		if isAppExtension(o.ext) {
			o.typ = ResultTypeApp
		}
	}
	o.text = strings.Join(words, " ")
	return o
}
func (o queryOptions) filter(items []search.SearchResult, now time.Time) []search.SearchResult {
	if !o.custom {
		return items
	}
	out := make([]search.SearchResult, 0, len(items))
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, it := range items {
		if o.drive != "" && !strings.EqualFold(filepath.VolumeName(it.Path), o.drive+":") {
			continue
		}
		if o.ext != "" && !strings.EqualFold(filepath.Ext(it.Path), "."+o.ext) {
			continue
		}
		if o.recent && it.LastLaunched <= 0 {
			continue
		}
		if o.today && (it.ModTime < start.Unix() || it.ModTime >= start.AddDate(0, 0, 1).Unix()) {
			continue
		}
		out = append(out, it)
	}
	if o.recent {
		slices.SortStableFunc(out, func(a, b search.SearchResult) int { return cmp.Compare(b.LastLaunched, a.LastLaunched) })
	}
	return out
}
func (o queryOptions) driveQuery() string {
	q := o.text
	if o.ext != "" {
		if o.typ == ResultTypeFolder || (o.typ == ResultTypeApp) != isAppExtension(o.ext) {
			return ""
		}
		q += " ext:" + o.ext
	}
	if o.drive != "" {
		q = o.drive + ": " + q
	}
	return strings.TrimSpace(q)
}
