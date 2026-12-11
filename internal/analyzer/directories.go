package analyzer

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DirectoryFile is one regular file inside a directory copy. RelPath is
// relative to the copy root.
type DirectoryFile struct {
	RelPath string
	Size    int64
}

// DirectoryCopy is one directory tree that belongs to a directory group.
type DirectoryCopy struct {
	Path        string
	RelPath     string
	ModTime     time.Time
	Size        int64
	Files       int
	Directories int
	Symlinks    int
}

// DirectoryGroup is a set of two or more identical directory trees. Nested
// lists the shared structure once, with paths relative to a copy root.
type DirectoryGroup struct {
	Size        int64
	Files       int
	Directories int
	Symlinks    int
	Copies      []DirectoryCopy
	Wasted      int64
	Nested      []DirectoryFile
}

// Entries counts every item inside one copy of the tree.
func (g DirectoryGroup) Entries() int { return g.Files + g.Directories + g.Symlinks }

// directoryNode is one directory while the matcher builds signatures.
type directoryNode struct {
	entry  Entry
	parent string
	kind   Kind

	children []directoryChild

	files       int
	directories int
	symlinks    int
	size        int64
	content     string
	nested      []DirectoryFile
}

type directoryChild struct {
	name string
	kind Kind
	size int64
	link string
	key  string
}

// matchDirectories groups identical directory trees below root. Content keys
// come from the file rule engine, so the comparison uses the same rules as the
// file matcher.
func matchDirectories(
	entries []Entry,
	groups []DuplicateGroup,
	aliases map[string]string,
	ctxErr func() error,
) []DirectoryGroup {
	keys := fileContentKeys(groups, aliases)
	nodes := make(map[string]*directoryNode)
	root := &directoryNode{entry: Entry{Path: "", RelPath: "."}, kind: KindDirectory}
	nodes["."] = root

	for _, entry := range entries {
		if entry.Kind != KindDirectory {
			continue
		}
		rel := cleanRel(entry.RelPath)
		nodes[rel] = &directoryNode{
			entry:  entry,
			parent: parentRel(rel),
			kind:   KindDirectory,
		}
	}
	for _, entry := range entries {
		if ctxErr != nil && ctxErr() != nil {
			return nil
		}
		rel := cleanRel(entry.RelPath)
		parent := parentRel(rel)
		node, ok := nodes[parent]
		if !ok {
			continue
		}
		switch entry.Kind {
		case KindFile:
			node.children = append(node.children, directoryChild{
				name: entry.Name,
				kind: KindFile,
				size: entry.Size,
				key:  fileKey(keys, entry.Path),
			})
		case KindSymlink:
			link := entry.LinkTarget
			if entry.LinkBroken {
				link += "\x00broken"
			}
			node.children = append(node.children, directoryChild{
				name: entry.Name,
				kind: KindSymlink,
				link: link,
			})
		case KindDirectory:
			node.children = append(node.children, directoryChild{
				name: entry.Name,
				kind: KindDirectory,
			})
		}
	}

	// Hash bottom-up so every child directory has its signature first.
	order := make([]string, 0, len(nodes))
	for rel := range nodes {
		order = append(order, rel)
	}
	sort.Slice(order, func(i, j int) bool {
		left, right := depthOf(order[i]), depthOf(order[j])
		if left != right {
			return left > right
		}
		return order[i] < order[j]
	})
	for _, rel := range order {
		node := nodes[rel]
		computeDirectoryContent(nodes, node, rel)
	}

	byContent := make(map[string][]*directoryNode)
	for rel, node := range nodes {
		if rel == "." {
			continue
		}
		byContent[node.content] = append(byContent[node.content], node)
	}

	candidates := make([]DirectoryGroup, 0)
	for _, matches := range byContent {
		if len(matches) < 2 {
			continue
		}
		sort.Slice(matches, func(i, j int) bool { return matches[i].entry.RelPath < matches[j].entry.RelPath })
		group := DirectoryGroup{
			Size:        matches[0].size,
			Files:       matches[0].files,
			Directories: matches[0].directories,
			Symlinks:    matches[0].symlinks,
			Nested:      append([]DirectoryFile(nil), matches[0].nested...),
		}
		for _, node := range matches {
			group.Copies = append(group.Copies, DirectoryCopy{
				Path:        node.entry.Path,
				RelPath:     node.entry.RelPath,
				ModTime:     node.entry.ModTime,
				Size:        node.size,
				Files:       node.files,
				Directories: node.directories,
				Symlinks:    node.symlinks,
			})
		}
		group.Wasted = group.Size * int64(len(group.Copies)-1)
		candidates = append(candidates, group)
	}

	// Parents first: a matching tree reports its children through the group
	// itself, so drop every later group that sits inside an already kept copy.
	sort.Slice(candidates, func(i, j int) bool {
		left, right := candidates[i].Entries(), candidates[j].Entries()
		if left != right {
			return left > right
		}
		if candidates[i].Size != candidates[j].Size {
			return candidates[i].Size > candidates[j].Size
		}
		return candidates[i].Copies[0].RelPath < candidates[j].Copies[0].RelPath
	})

	kept := make([]DirectoryGroup, 0, len(candidates))
	covered := make([]string, 0)
	for _, group := range candidates {
		if anyNested(group, covered) {
			continue
		}
		kept = append(kept, group)
		for _, copy := range group.Copies {
			covered = append(covered, cleanRel(copy.RelPath))
		}
	}
	return kept
}

func anyNested(group DirectoryGroup, covered []string) bool {
	for _, copy := range group.Copies {
		rel := cleanRel(copy.RelPath)
		for _, root := range covered {
			if rel == root || strings.HasPrefix(rel, root+"/") {
				return true
			}
		}
	}
	return false
}

func computeDirectoryContent(nodes map[string]*directoryNode, node *directoryNode, rel string) {
	children := append([]directoryChild(nil), node.children...)
	for index := range children {
		if children[index].kind != KindDirectory {
			continue
		}
		childRel := childRel(rel, children[index].name)
		child, ok := nodes[childRel]
		if !ok {
			continue
		}
		children[index].key = child.content
		node.directories += child.directories + 1
		node.files += child.files
		node.symlinks += child.symlinks
		node.size += child.size
		for _, nested := range child.nested {
			node.nested = append(node.nested, DirectoryFile{
				RelPath: childRelName(children[index].name, nested.RelPath),
				Size:    nested.Size,
			})
		}
	}
	sort.Slice(children, func(i, j int) bool {
		if children[i].name != children[j].name {
			return children[i].name < children[j].name
		}
		return children[i].kind < children[j].kind
	})

	hasher := sha256.New()
	for _, child := range children {
		switch child.kind {
		case KindFile:
			node.files++
			node.size += child.size
			node.nested = append(node.nested, DirectoryFile{RelPath: child.name, Size: child.size})
			hasher.Write([]byte("f\x00"))
			hasher.Write([]byte(child.name))
			hasher.Write([]byte("\x00"))
			hasher.Write([]byte(formatInt(child.size)))
			hasher.Write([]byte("\x00"))
			hasher.Write([]byte(child.key))
		case KindSymlink:
			node.symlinks++
			hasher.Write([]byte("l\x00"))
			hasher.Write([]byte(child.name))
			hasher.Write([]byte("\x00"))
			hasher.Write([]byte(child.link))
		case KindDirectory:
			hasher.Write([]byte("d\x00"))
			hasher.Write([]byte(child.name))
			hasher.Write([]byte("\x00"))
			hasher.Write([]byte(child.key))
		}
		hasher.Write([]byte("\x00\x00"))
	}
	node.content = hex.EncodeToString(hasher.Sum(nil))
	sort.Slice(node.nested, func(i, j int) bool { return node.nested[i].RelPath < node.nested[j].RelPath })
}

func fileContentKeys(groups []DuplicateGroup, aliases map[string]string) map[string]string {
	keys := make(map[string]string)
	for index, group := range groups {
		key := "g" + formatInt(int64(index))
		for _, file := range group.Files {
			keys[file.Path] = key
		}
	}
	if len(aliases) > 0 {
		for alias, target := range aliases {
			if key, ok := keys[target]; ok {
				keys[alias] = key
			}
		}
	}
	return keys
}

func fileKey(keys map[string]string, path string) string {
	if key, ok := keys[path]; ok {
		return key
	}
	return "u\x00" + path
}

func formatInt(value int64) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	buffer := make([]byte, 0, 20)
	for value > 0 {
		buffer = append(buffer, byte('0'+value%10))
		value /= 10
	}
	if negative {
		buffer = append(buffer, '-')
	}
	for left, right := 0, len(buffer)-1; left < right; left, right = left+1, right-1 {
		buffer[left], buffer[right] = buffer[right], buffer[left]
	}
	return string(buffer)
}

func cleanRel(rel string) string {
	cleaned := filepath.ToSlash(filepath.Clean(rel))
	if cleaned == "" {
		return "."
	}
	return cleaned
}

func parentRel(rel string) string {
	parent := filepath.ToSlash(filepath.Dir(rel))
	if parent == "" {
		return "."
	}
	return parent
}

func depthOf(rel string) int {
	if rel == "." {
		return 0
	}
	return strings.Count(rel, "/") + 1
}

func childRel(parent, name string) string {
	if parent == "." {
		return name
	}
	return parent + "/" + name
}

func childRelName(parent, rel string) string {
	if rel == "" {
		return parent
	}
	return parent + "/" + rel
}

// excludeDirectoryMembers drops files that are already covered by a directory
// group and recomputes each surviving group. Files shared by two directory
// copies are part of the directory waste, not separate file waste.
func excludeDirectoryMembers(groups []DuplicateGroup, directories []DirectoryGroup) []DuplicateGroup {
	if len(groups) == 0 || len(directories) == 0 {
		return groups
	}
	roots := make([]string, 0, len(directories)*2)
	for _, group := range directories {
		for _, copyEntry := range group.Copies {
			roots = append(roots, copyEntry.Path)
		}
	}
	out := make([]DuplicateGroup, 0, len(groups))
	for _, group := range groups {
		files := make([]DuplicateFile, 0, len(group.Files))
		var total, largest int64
		for _, file := range group.Files {
			if withinAnyDirectory(file.Path, roots) {
				continue
			}
			total += file.Size
			if file.Size > largest {
				largest = file.Size
			}
			files = append(files, file)
		}
		if len(files) < 2 {
			continue
		}
		out = append(out, DuplicateGroup{
			Size:       largest,
			Files:      files,
			Wasted:     total - largest,
			Similarity: group.Similarity,
		})
	}
	return out
}

// withinAnyDirectory reports whether child sits strictly below one of roots.
func withinAnyDirectory(child string, roots []string) bool {
	for _, root := range roots {
		relative, err := filepath.Rel(root, child)
		if err != nil {
			continue
		}
		if relative == "." {
			return false
		}
		if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
