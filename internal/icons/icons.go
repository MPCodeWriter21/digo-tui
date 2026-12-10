// Package icons maps files, folders, and special directories to nerd font
// glyphs. Rendering code calls For only when the user enabled nerd fonts.
package icons

import (
	"path"
	"strings"

	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

// Glyphs use the nerd fonts private-use area. Each constant is one cell in a
// patched font; terminals without the font show a box or a blank cell.
const (
	FolderIcon = "\ue5ff"
	FileIcon   = "\uf15b"
	LinkIcon   = "\uf0c1"

	gitIcon     = "\ue702"
	pythonIcon  = "\ue73c"
	nodeIcon    = "\ue718"
	moduleIcon  = "\ue5ff"
	goIcon      = "\ue627"
	rustIcon    = "\ue68b"
	vscodeIcon  = "\ue70c"
	chromeIcon  = "\ue743"
	firefoxIcon = "\ue745"
	ipythonIcon = "\uf489"
	cargoIcon   = "\ue7a8"
	cacheIcon   = "\uf49b"
)

var kindIcons = map[special.Kind]string{
	special.Git:            gitIcon,
	special.PythonVenv:     pythonIcon,
	special.NodeProject:    nodeIcon,
	special.NodeModules:    moduleIcon,
	special.GoModule:       goIcon,
	special.RustProject:    rustIcon,
	special.VSCode:         vscodeIcon,
	special.ChromeProfile:  chromeIcon,
	special.FirefoxProfile: firefoxIcon,
	special.IPythonProfile: ipythonIcon,
	special.CargoTarget:    cargoIcon,
	special.Cache:          cacheIcon,
}

var filenameIcons = map[string]string{
	"dockerfile":       "\uf0868",
	"makefile":         "\ue779",
	"gnumakefile":      "\ue779",
	"license":          "\ue60a",
	"copying":          "\ue60a",
	".gitignore":       gitIcon,
	".gitattributes":   gitIcon,
	"go.mod":           goIcon,
	"go.sum":           goIcon,
	"cargo.toml":       rustIcon,
	"cargo.lock":       rustIcon,
	"pyvenv.cfg":       pythonIcon,
	"requirements.txt": pythonIcon,
}

var extensionIcons = map[string]string{
	"go":       goIcon,
	"py":       "\ue606",
	"pyi":      "\ue606",
	"rs":       rustIcon,
	"js":       "\ue60c",
	"mjs":      "\ue60c",
	"cjs":      "\ue60c",
	"jsx":      "\ue625",
	"ts":       "\ue628",
	"tsx":      "\ue7ba",
	"json":     "\ue60b",
	"jsonc":    "\ue60b",
	"md":       "\uf48a",
	"markdown": "\uf48a",
	"toml":     "\ue6b2",
	"yaml":     "\ue8eb",
	"yml":      "\ue8eb",
	"ini":      "\ue615",
	"cfg":      "\ue615",
	"conf":     "\ue615",
	"sh":       "\ue795",
	"bash":     "\ue795",
	"zsh":      "\ue795",
	"fish":     "\ue795",
	"ps1":      "\uf0a0",
	"html":     "\ue736",
	"htm":      "\ue736",
	"css":      "\ue6b8",
	"scss":     "\ue603",
	"sass":     "\ue603",
	"less":     "\ue603",
	"svg":      "\uf0721",
	"png":      "\ue60d",
	"jpg":      "\ue60d",
	"jpeg":     "\ue60d",
	"gif":      "\ue60d",
	"webp":     "\ue60d",
	"ico":      "\ue60d",
	"bmp":      "\ue60d",
	"pdf":      "\ueaeb",
	"zip":      "\uf410",
	"tar":      "\uf410",
	"gz":       "\uf410",
	"bz2":      "\uf410",
	"xz":       "\uf410",
	"7z":       "\uf410",
	"rar":      "\uf410",
	"mp3":      "\uf001",
	"wav":      "\uf001",
	"flac":     "\uf001",
	"ogg":      "\uf001",
	"mp4":      "\ue69f",
	"mkv":      "\ue69f",
	"avi":      "\ue69f",
	"mov":      "\ue69f",
	"webm":     "\ue69f",
	"sql":      "\ue706",
	"db":       "\ue706",
	"sqlite":   "\ue706",
	"lock":     "\ue672",
	"log":      "\uf0331",
	"txt":      FileIcon,
	"woff":     "\uf031",
	"woff2":    "\uf031",
	"ttf":      "\uf031",
	"otf":      "\uf031",
	"exe":      "\ueae8",
	"dll":      "\ueb9c",
	"so":       "\ueb9c",
	"dylib":    "\ueb9c",
	"bin":      "\ueae8",
}

// For returns the glyph for one listing entry. A recognized special directory
// keeps its role icon instead of the generic folder.
func For(name string, isDir bool, kind special.Kind) string {
	if isDir {
		if icon, ok := kindIcons[kind]; ok {
			return icon
		}
		return FolderIcon
	}
	return File(name)
}

// File returns the glyph for a regular file selected by name and extension.
func File(name string) string {
	lower := strings.ToLower(name)
	if icon, ok := filenameIcons[lower]; ok {
		return icon
	}

	extension := strings.TrimPrefix(path.Ext(lower), ".")
	if icon, ok := extensionIcons[extension]; ok {
		return icon
	}
	return FileIcon
}
