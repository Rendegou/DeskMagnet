package nativeui

import (
	"sort"
	"strings"

	"deskmagnet/internal/desktop"
	"deskmagnet/internal/driveindex"
	"deskmagnet/internal/search"
)

// ResultType selects the top-level content bucket: Apps, Files, or Folders.
type ResultType string

const (
	ResultTypeApp    ResultType = "app"
	ResultTypeFile   ResultType = "file"
	ResultTypeFolder ResultType = "folder"
)

// DriveResultLimit caps per-query disk results returned from mmap drive index.
const DriveResultLimit = 200

func isAppExtension(ext string) bool {
	return driveindex.IsAppExtension([]byte(strings.TrimPrefix(strings.TrimSpace(ext), ".")))
}

// ReadyDriveLetters returns sorted drive letters whose mmap index is enabled and ready.
func ReadyDriveLetters(drives []driveindex.DriveStatus) []string {
	var out []string
	for _, d := range drives {
		if d.Enabled && d.State == "ready" {
			out = append(out, d.Letter)
		}
	}
	sort.Strings(out)
	return out
}

// ShouldSearchDrives reports whether active query should blend indexed drive results.
func ShouldSearchDrives(activeView, group, query string, drives []driveindex.DriveStatus) bool {
	return activeView == "all" &&
		group == "all" &&
		strings.TrimSpace(query) != "" &&
		len(ReadyDriveLetters(drives)) > 0
}

// FilterDesktopResultsByType filters desktop results by App / File / Folder tab.
func FilterDesktopResultsByType(results []search.SearchResult, typ ResultType) []search.SearchResult {
	out := make([]search.SearchResult, 0, len(results))
	for _, r := range results {
		switch typ {
		case ResultTypeFolder:
			if r.Kind == "folder" {
				out = append(out, r)
			}
		case ResultTypeApp:
			if r.Kind == "app" {
				out = append(out, r)
			}
		default:
			if r.Kind == "file" {
				out = append(out, r)
			}
		}
	}
	return out
}

func driveItemMatchesType(d driveindex.DriveSearchItem, typ ResultType) bool {
	switch typ {
	case ResultTypeFolder:
		return d.IsDir
	case ResultTypeApp:
		return !d.IsDir && isAppExtension(d.Ext)
	default:
		return !d.IsDir && !isAppExtension(d.Ext)
	}
}

func normalizeResultPath(p string) string {
	s := strings.TrimSpace(p)
	s = strings.TrimPrefix(s, `\\?\`)
	s = strings.ReplaceAll(s, "/", `\`)
	for strings.Contains(s, `\\`) {
		s = strings.ReplaceAll(s, `\\`, `\`)
	}
	s = strings.TrimRight(s, `\`)
	return strings.ToLower(s)
}

func pathBase(norm string) string {
	if i := strings.LastIndexByte(norm, '\\'); i >= 0 {
		return norm[i+1:]
	}
	return norm
}

type identityClaims struct {
	paths        map[string]bool
	bases        map[string]bool
	fileIDs      map[string]bool
	productKeys  map[string]bool
	installRoots map[string]bool
}

func newIdentityClaims() identityClaims {
	return identityClaims{
		paths:        map[string]bool{},
		bases:        map[string]bool{},
		fileIDs:      map[string]bool{},
		productKeys:  map[string]bool{},
		installRoots: map[string]bool{},
	}
}

func addNormSet(dst map[string]bool, vals []string) {
	for _, v := range vals {
		if s := strings.ToLower(strings.TrimSpace(v)); s != "" {
			dst[s] = true
		}
	}
}

func addPathSet(paths, bases map[string]bool, vals []string) {
	for _, v := range vals {
		if n := normalizeResultPath(v); n != "" {
			paths[n] = true
			if b := pathBase(n); b != "" {
				bases[b] = true
			}
		}
	}
}

func collectDesktopClaims(results []search.SearchResult, includeIdentity bool) identityClaims {
	c := newIdentityClaims()
	for _, it := range results {
		addPathSet(c.paths, c.bases, []string{it.Path, it.TargetPath})
		if !includeIdentity || it.App == nil {
			continue
		}
		addPathSet(c.paths, c.bases, it.App.Paths)
		addNormSet(c.fileIDs, it.App.FileIDs)
		addNormSet(c.productKeys, it.App.ProductKeys)
		addNormSet(c.installRoots, it.App.InstallRoots)
	}
	return c
}

func driveAppConflicts(d driveindex.DriveSearchItem, claims identityClaims, desktopMode bool) bool {
	rawPaths := make([]string, 0, 4)
	rawPaths = append(rawPaths, d.Path)
	if d.App != nil {
		rawPaths = append(rawPaths, d.App.Paths...)
	}
	normPaths := make([]string, 0, len(rawPaths))
	for _, p := range rawPaths {
		if n := normalizeResultPath(p); n != "" {
			if claims.paths[n] {
				return true
			}
			normPaths = append(normPaths, n)
		}
	}
	if d.App == nil {
		return false
	}
	for _, f := range d.App.FileIDs {
		if claims.fileIDs[strings.ToLower(strings.TrimSpace(f))] {
			return true
		}
	}
	hasProduct := false
	matchedProduct := false
	for _, pk := range d.App.ProductKeys {
		k := strings.ToLower(strings.TrimSpace(pk))
		if k == "" {
			continue
		}
		hasProduct = true
		if claims.productKeys[k] {
			matchedProduct = true
			break
		}
	}
	if matchedProduct {
		return true
	}
	sameRoot := false
	for _, r := range d.App.InstallRoots {
		if claims.installRoots[strings.ToLower(strings.TrimSpace(r))] {
			sameRoot = true
			break
		}
	}
	if !sameRoot {
		return false
	}
	if desktopMode && hasProduct && len(claims.productKeys) > 0 {
		return false
	}
	for _, np := range normPaths {
		if claims.bases[pathBase(np)] {
			return true
		}
	}
	return false
}

func recordDriveIdentity(d driveindex.DriveSearchItem, seen *identityClaims) {
	addPathSet(seen.paths, seen.bases, []string{d.Path})
	if d.App == nil {
		return
	}
	addPathSet(seen.paths, seen.bases, d.App.Paths)
	addNormSet(seen.fileIDs, d.App.FileIDs)
	addNormSet(seen.productKeys, d.App.ProductKeys)
	addNormSet(seen.installRoots, d.App.InstallRoots)
}

func driveItemToSearchResult(d driveindex.DriveSearchItem) search.SearchResult {
	shortDir := d.Dir
	if len(shortDir) > 28 {
		parts := strings.Split(shortDir, `\`)
		if len(parts) >= 2 {
			shortDir = d.Drive + `:\…\` + strings.Join(parts[len(parts)-2:], `\`)
		}
	}
	kind := desktop.KindFile
	if !d.IsDir && isAppExtension(d.Ext) {
		kind = desktop.KindApp
	}
	folderColor, folderDark, folderStamp := "", "", ""
	if d.IsDir {
		kind = desktop.KindFolder
		folderColor = "#3B82F6"
		folderDark = "#2563EB"
		folderStamp = "doc"
	}
	if !d.SizeKnown {
		d.Size = -1
	}
	return search.SearchResult{
		DesktopItem: desktop.DesktopItem{
			ID:      d.ID,
			Name:    d.Name,
			RawName: d.Name,
			Path:    d.Path,
			Kind:    kind,
			Ext:     d.Ext,
			Size:    d.Size, ModTime: d.Modified, Category: "disk",
			BadgeColor:   d.BadgeColor,
			FolderColor:  folderColor,
			FolderDark:   folderDark,
			FolderStamp:  folderStamp,
			ParentFolder: shortDir,
			ParentColor:  d.BadgeColor,
		},
		Score:         d.Score,
		HighlightFrom: d.HighlightFrom,
		HighlightTo:   d.HighlightTo,
	}
}

// MergeDriveResults blends indexed disk matches into ranked desktop results,
// deduplicating executables via AppIdentity and keeping desktop hits first on ties.
func MergeDriveResults(desktopResults []search.SearchResult, driveResp *driveindex.DriveSearchResponse, typ ResultType) []search.SearchResult {
	return mergeOrderedResults(desktopResults, driveResp, typ, "")
}

func mergeOrderedResults(desktopResults []search.SearchResult, driveResp *driveindex.DriveSearchResponse, typ ResultType, order string) []search.SearchResult {
	if driveResp == nil || len(driveResp.Items) == 0 {
		return desktopResults
	}
	isApp := typ == ResultTypeApp
	claims := collectDesktopClaims(desktopResults, isApp)
	seenDrive := newIdentityClaims()

	merged := make([]search.SearchResult, 0, len(desktopResults)+len(driveResp.Items))
	merged = append(merged, desktopResults...)
	for _, di := range driveResp.Items {
		if !driveItemMatchesType(di, typ) {
			continue
		}
		norm := normalizeResultPath(di.Path)
		if claims.paths[norm] || seenDrive.paths[norm] {
			continue
		}
		if isApp {
			if di.Helper {
				continue
			}
			if di.App == nil {
				seenDrive.paths[norm] = true
				seenDrive.bases[pathBase(norm)] = true
			} else {
				if driveAppConflicts(di, claims, true) || driveAppConflicts(di, seenDrive, false) {
					continue
				}
				recordDriveIdentity(di, &seenDrive)
			}
		} else {
			seenDrive.paths[norm] = true
		}
		merged = append(merged, driveItemToSearchResult(di))
	}
	if len(merged) == len(desktopResults) {
		return desktopResults
	}
	if order != "" {
		sortResults(merged, order)
		return merged
	}
	less := func(i, j int) bool { return merged[i].Score > merged[j].Score }
	if !sort.SliceIsSorted(merged, less) {
		sort.SliceStable(merged, less)
	}
	return merged
}
