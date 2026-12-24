//go:build windows

// Package appidentity resolves lightweight Windows application identities so a
// desktop shortcut and a scanned disk executable can be recognized as the same app.
//
// Signals, strongest first:
//   - FileID (volume serial + file index) for the target/icon executable
//   - normalized canonical executable paths (target + shortcut IconLocation)
//   - PE VersionInfo ProductName + CompanyName
//   - install-root directory (version folders such as app-1.2.3 stripped)
//
// Everything is cached by path + mtime/size, and only intended for candidates at
// merge/query time — never during the full-drive index build.
package appidentity

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Identity is the comparable metadata exposed to the frontend merge layer.
type Identity struct {
	FileIDs      []string `json:"fileIds,omitempty"`
	Paths        []string `json:"paths,omitempty"`
	InstallRoots []string `json:"installRoots,omitempty"`
	ProductKeys  []string `json:"productKeys,omitempty"`
}

var (
	versionDLL                  = windows.NewLazySystemDLL("version.dll")
	procGetFileVersionInfoSizeW = versionDLL.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfoW     = versionDLL.NewProc("GetFileVersionInfoW")
	procVerQueryValueW          = versionDLL.NewProc("VerQueryValueW")
)

type cacheEntry struct {
	mtime    int64 // -1 marks a missing/unreadable file (negative cache)
	size     int64
	identity *Identity
}

const (
	// maxCachedExecutables bounds the identity cache; once full, existing entries
	// keep refreshing but new paths are no longer admitted.
	maxCachedExecutables = 8192
	negativeCacheMtime   = -1
)

var (
	exeCache      sync.Map // normalized path -> cacheEntry
	exeCacheCount atomic.Int64
)

// ForExecutable builds an identity for a Windows executable-like file (.exe/.com/.msi).
// Paths are lazy/cached; missing files still produce path/root metadata.
func ForExecutable(raw string) *Identity {
	if raw == "" {
		return nil
	}
	expanded := expandEnv(raw)
	norm := normalizePath(expanded)
	if norm == "" {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(norm))
	if ext != ".exe" && ext != ".com" && ext != ".msi" {
		return nil
	}

	if cached, ok := cachedIdentity(norm); ok {
		return cached
	}
	st, err := os.Stat(norm)
	if err != nil {
		id := buildIdentity(expanded, norm, ext)
		storeIdentity(norm, negativeCacheMtime, -1, id)
		return id
	}
	id := buildIdentity(expanded, norm, ext)
	storeIdentity(norm, st.ModTime().UnixNano(), st.Size(), id)
	return id
}

// cachedIdentity returns a cached identity when the file state still matches.
func cachedIdentity(norm string) (*Identity, bool) {
	raw, ok := exeCache.Load(norm)
	if !ok {
		return nil, false
	}
	entry, ok := raw.(cacheEntry)
	if !ok {
		return nil, false
	}
	st, err := os.Stat(norm)
	if entry.mtime == negativeCacheMtime {
		// Negative entry: valid only while the file is still missing.
		if err != nil {
			return entry.identity, true
		}
		return nil, false
	}
	if err != nil || entry.mtime != st.ModTime().UnixNano() || entry.size != st.Size() {
		return nil, false
	}
	return entry.identity, true
}

func storeIdentity(norm string, mtime, size int64, id *Identity) {
	entry := cacheEntry{mtime: mtime, size: size, identity: id}
	if _, loaded := exeCache.LoadOrStore(norm, entry); loaded {
		exeCache.Store(norm, entry)
		return
	}
	// Past the cap we keep refreshing existing entries but stop admitting new
	// paths, which keeps memory bounded for broad drive scans.
	if exeCacheCount.Add(1) > maxCachedExecutables {
		exeCache.Delete(norm)
		exeCacheCount.Store(maxCachedExecutables)
	}
}

// ReferenceIdentity combines the shortcut target and its IconLocation executable
// (when the icon points at an .exe). Web/URL shortcuts should not call this.
func ReferenceIdentity(targetPath, iconLocation string) *Identity {
	out := &Identity{}
	if t := strings.TrimSpace(targetPath); t != "" {
		lower := strings.ToLower(t)
		if !strings.Contains(t, "://") && !strings.HasPrefix(lower, "shell:") && !strings.HasPrefix(lower, "uuc:") {
			mergeIdentity(out, ForExecutable(t))
		}
	}
	if iconExe := IconExeFromLocation(iconLocation); iconExe != "" {
		mergeIdentity(out, ForExecutable(iconExe))
	}
	if len(out.FileIDs) == 0 && len(out.Paths) == 0 && len(out.InstallRoots) == 0 && len(out.ProductKeys) == 0 {
		return nil
	}
	return out
}

// IconExeFromLocation extracts an .exe path from a shortcut's IconLocation value,
// e.g. `"C:\Program Files\Google\Chrome\Application\chrome.exe",0`.
// Returns "" for .ico/.dll icons.
func IconExeFromLocation(loc string) string {
	s := strings.TrimSpace(loc)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		rest := s[1:]
		if idx := strings.Index(rest, `"`); idx >= 0 {
			s = rest[:idx]
		} else {
			s = strings.Trim(s, `"`)
		}
	} else if idx := strings.LastIndex(s, ","); idx > 0 {
		tail := strings.TrimSpace(s[idx+1:])
		if isSignedInt(tail) {
			s = s[:idx]
		}
	}
	s = strings.Trim(strings.TrimSpace(s), `"`)
	s = expandEnv(s)
	if s == "" || !filepath.IsAbs(s) {
		return ""
	}
	switch strings.ToLower(filepath.Ext(s)) {
	case ".exe", ".com":
		return s
	default:
		return ""
	}
}

// InstallRootForPath returns the normalized install-root directory for an executable path,
// stripping common version subdirectories such as `app-1.2.3` or `1.2.3`.
func InstallRootForPath(exePath string) string {
	norm := normalizePath(expandEnv(exePath))
	if norm == "" {
		return ""
	}
	if resolved := canonicalPath(norm); resolved != "" {
		norm = resolved
	}
	dir := filepath.Dir(norm)
	for i := 0; i < 2; i++ {
		base := filepath.Base(dir)
		if !isVersionDir(base) {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return strings.ToLower(dir)
}

// NormalizePath exposes the lexical path normalization used for identity keys.
func NormalizePath(raw string) string {
	return normalizePath(expandEnv(raw))
}

// IsHelperExe reports whether an executable file name is typically an installer,
// updater, uninstaller, crash handler, or helper binary rather than the primary app.
func IsHelperExe(name string) bool {
	base := strings.ToLower(strings.TrimSpace(filepath.Base(name)))
	if !strings.HasSuffix(base, ".exe") {
		return false
	}
	stem := strings.TrimSuffix(base, ".exe")
	if stem == "" {
		return false
	}
	prefixes := []string{
		"unins", "uninstall", "update", "updater", "setup", "installer",
		"vcredist", "vc_redist", "oobesetup", "elevate", "crash",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(stem, p) {
			return true
		}
	}
	fragments := []string{"helper", "crashpad", "crashreporter", "uninstaller", "updater"}
	for _, f := range fragments {
		if strings.Contains(stem, f) {
			return true
		}
	}
	suffixes := []string{"_proxy", "-proxy", "-service", "_service"}
	for _, s := range suffixes {
		if strings.HasSuffix(stem, s) {
			return true
		}
	}
	return false
}

func buildIdentity(expanded, norm, ext string) *Identity {
	id := &Identity{}
	addUnique(&id.Paths, norm)
	canon := canonicalPath(norm)
	if canon != "" && canon != norm {
		addUnique(&id.Paths, canon)
	}
	if fid := fileIDOf(expanded); fid != "" {
		addUnique(&id.FileIDs, strings.ToUpper(fid))
	}
	rootBase := norm
	if canon != "" {
		rootBase = canon
	}
	if root := installRootFromNormalized(rootBase); root != "" {
		addUnique(&id.InstallRoots, root)
	}
	if ext == ".exe" || ext == ".com" {
		if pk := productKeyOf(expanded); pk != "" {
			addUnique(&id.ProductKeys, pk)
		}
	}
	if len(id.FileIDs) == 0 && len(id.Paths) == 0 && len(id.InstallRoots) == 0 && len(id.ProductKeys) == 0 {
		return nil
	}
	return id
}

func mergeIdentity(dst, src *Identity) {
	if dst == nil || src == nil {
		return
	}
	for _, v := range src.FileIDs {
		addUnique(&dst.FileIDs, v)
	}
	for _, v := range src.Paths {
		addUnique(&dst.Paths, v)
	}
	for _, v := range src.InstallRoots {
		addUnique(&dst.InstallRoots, v)
	}
	for _, v := range src.ProductKeys {
		addUnique(&dst.ProductKeys, v)
	}
}

func addUnique(list *[]string, v string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return
	}
	for _, existing := range *list {
		if existing == v {
			return
		}
	}
	*list = append(*list, v)
}

func expandEnv(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || !strings.Contains(s, "%") {
		return s
	}
	src, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return s
	}
	n, err := windows.ExpandEnvironmentStrings(src, nil, 0)
	if err != nil || n == 0 {
		return s
	}
	buf := make([]uint16, n)
	n2, err := windows.ExpandEnvironmentStrings(src, &buf[0], n)
	if err != nil || n2 == 0 || n2 > n {
		return s
	}
	return windows.UTF16ToString(buf)
}

func normalizePath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.Trim(s, `"`)
	s = strings.ReplaceAll(s, "/", `\`)
	lowerPrefix := strings.ToLower(s)
	if strings.HasPrefix(lowerPrefix, `\\?\unc\`) {
		s = `\\` + s[len(`\\?\unc\`):]
	} else if strings.HasPrefix(s, `\\?\`) {
		s = s[len(`\\?\`):]
	}
	s = filepath.Clean(s)
	if len(s) > 3 && strings.HasSuffix(s, `\`) {
		s = strings.TrimSuffix(s, `\`)
	}
	return strings.ToLower(s)
}

func canonicalPath(norm string) string {
	if norm == "" || !filepath.IsAbs(norm) {
		return norm
	}
	if resolved, err := filepath.EvalSymlinks(norm); err == nil && resolved != "" {
		return normalizePath(resolved)
	}
	return norm
}

func fileIDOf(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	h, err := windows.CreateFile(
		p,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return ""
	}
	return fmt.Sprintf("%08X:%08X%08X", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)
}

func installRootFromNormalized(norm string) string {
	dir := filepath.Dir(norm)
	for i := 0; i < 2; i++ {
		base := filepath.Base(dir)
		if !isVersionDir(base) {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return strings.ToLower(dir)
}

func isVersionDir(base string) bool {
	b := strings.ToLower(strings.TrimSpace(base))
	if b == "" {
		return false
	}
	if strings.HasPrefix(b, "app-") && hasDigit(b[len("app-"):]) {
		return true
	}
	if strings.HasPrefix(b, "v") && isNumericVersion(b[1:]) {
		return true
	}
	return isNumericVersion(b)
}

func isNumericVersion(s string) bool {
	if s == "" {
		return false
	}
	digits, dots := 0, 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.':
			dots++
		default:
			return false
		}
	}
	return digits > 0 && dots >= 1
}

func isSignedInt(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '-' || s[0] == '+' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func productKeyOf(path string) string {
	var values map[string]string
	var handle uint32
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	size, _, _ := procGetFileVersionInfoSizeW.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&handle)),
	)
	if size == 0 || size > 16<<20 {
		return ""
	}
	buf := make([]byte, size)
	ok, _, _ := procGetFileVersionInfoW.Call(
		uintptr(unsafe.Pointer(p)),
		0,
		size,
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if ok == 0 {
		return ""
	}
	values = readVersionStrings(buf)
	if len(values) == 0 {
		return ""
	}

	clean := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.NewReplacer("®", "", "™", "", "(r)", "", "(tm)", "").Replace(s)
		return strings.Join(strings.Fields(s), " ")
	}
	product := clean(firstNonEmpty(values["ProductName"], values["FileDescription"], values["InternalName"]))
	if product == "" {
		orig := clean(values["OriginalFilename"])
		product = strings.TrimSuffix(orig, filepath.Ext(orig))
	}
	if product == "" || isGenericProduct(product) {
		return ""
	}
	company := clean(values["CompanyName"])
	if company != "" && company != product {
		return company + "|" + product
	}
	return product
}

// isGenericProduct filters version strings shared by unrelated binaries (notably
// every built-in Windows executable reports "Microsoft Windows Operating System").
func isGenericProduct(product string) bool {
	switch product {
	case "microsoft windows operating system",
		"windows operating system",
		"microsoft windows",
		"windows installer",
		"windows installer - unicode",
		"microsoft windows installer",
		"setup",
		"installer",
		"application",
		"program",
		"launcher",
		"updater",
		"helper":
		return true
	}
	return false
}

func readVersionStrings(buf []byte) map[string]string {
	query := func(sub string) string {
		q, err := windows.UTF16PtrFromString(sub)
		if err != nil {
			return ""
		}
		var ptr unsafe.Pointer
		var length uint32
		ok, _, _ := procVerQueryValueW.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(q)),
			uintptr(unsafe.Pointer(&ptr)),
			uintptr(unsafe.Pointer(&length)),
		)
		if ok == 0 || ptr == nil || length == 0 {
			return ""
		}
		return strings.TrimSpace(windows.UTF16PtrToString((*uint16)(ptr)))
	}

	var languages []string
	q, err := windows.UTF16PtrFromString(`\VarFileInfo\Translation`)
	if err == nil {
		var ptr unsafe.Pointer
		var length uint32
		ok, _, _ := procVerQueryValueW.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(q)),
			uintptr(unsafe.Pointer(&ptr)),
			uintptr(unsafe.Pointer(&length)),
		)
		if ok != 0 && ptr != nil && length >= 4 {
			raw := unsafe.Slice((*byte)(ptr), int(length))
			for i := 0; i+3 < len(raw); i += 4 {
				lang := uint16(raw[i]) | uint16(raw[i+1])<<8
				cp := uint16(raw[i+2]) | uint16(raw[i+3])<<8
				langCode := fmt.Sprintf("%04X%04X", lang, cp)
				found := false
				for _, existing := range languages {
					if existing == langCode {
						found = true
						break
					}
				}
				if !found {
					languages = append(languages, langCode)
				}
			}
		}
	}
	for _, fallback := range []string{"040904B0", "040904E4", "000004B0", "000004E4"} {
		found := false
		for _, existing := range languages {
			if existing == fallback {
				found = true
				break
			}
		}
		if !found {
			languages = append(languages, fallback)
		}
	}

	result := map[string]string{}
	for _, field := range []string{"ProductName", "CompanyName", "FileDescription", "OriginalFilename", "InternalName"} {
		for _, lang := range languages {
			if v := query(`\StringFileInfo\` + lang + `\` + field); v != "" {
				result[field] = v
				break
			}
		}
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
