package keptcore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

func EnsureNodeIDs(nodes []SyncNode) {
	for i := range nodes {
		if nodes[i].ID == "" {
			nodes[i].ID = NewID()
		}
		if nodes[i].IsFolder() {
			EnsureNodeIDs(nodes[i].Children)
		}
	}
}

func CloneNodes(nodes []SyncNode) []SyncNode {
	if nodes == nil {
		return nil
	}
	out := make([]SyncNode, len(nodes))
	for i, n := range nodes {
		n.Children = CloneNodes(n.Children)
		out[i] = n
	}
	return out
}

func CountBookmarks(nodes []SyncNode) int {
	total := 0
	for _, n := range nodes {
		if n.IsBookmark() {
			total++
		} else {
			total += CountBookmarks(n.Children)
		}
	}
	return total
}

func FlattenBookmarks(nodes []SyncNode) []BookmarkItem {
	var out []BookmarkItem
	var walk func([]SyncNode, []string)
	walk = func(list []SyncNode, prefix []string) {
		for _, n := range list {
			if n.IsBookmark() {
				id := n.ID
				if id == "" {
					id = NewID()
				}
				comps := append([]string(nil), prefix...)
				out = append(out, BookmarkItem{
					ID:               id,
					Title:            n.Title,
					URL:              n.URL,
					FolderComponents: comps,
					FolderPath:       strings.Join(comps, " / "),
				})
				continue
			}
			title := strings.TrimSpace(n.Title)
			nextPrefix := prefix
			if title != "" {
				nextPrefix = append(append([]string(nil), prefix...), title)
			}
			walk(n.Children, nextPrefix)
		}
	}
	walk(nodes, nil)
	return out
}

func BuildFolderSummaries(nodes []SyncNode) []FolderSummary {
	var walk func([]SyncNode, []string, int) []FolderSummary
	walk = func(list []SyncNode, prefix []string, depth int) []FolderSummary {
		var out []FolderSummary
		for _, n := range list {
			if !n.IsFolder() {
				continue
			}
			name := strings.TrimSpace(n.Title)
			if name == "" {
				name = "未命名文件夹"
			}
			comps := append(append([]string(nil), prefix...), name)
			direct := 0
			for _, c := range n.Children {
				if c.IsBookmark() {
					direct++
				}
			}
			children := walk(n.Children, comps, depth+1)
			total := direct
			for _, sub := range children {
				total += sub.TotalCount
			}
			out = append(out, FolderSummary{
				Path:        strings.Join(comps, " / "),
				Components:  comps,
				Name:        name,
				Depth:       depth,
				DirectCount: direct,
				TotalCount:  total,
				Children:    children,
			})
		}
		return out
	}
	return walk(nodes, nil, 0)
}

func FlattenFolderPaths(nodes []SyncNode) []string {
	var out []string
	var walk func([]FolderSummary)
	walk = func(list []FolderSummary) {
		for _, f := range list {
			out = append(out, f.Path)
			walk(f.Children)
		}
	}
	walk(BuildFolderSummaries(nodes))
	return out
}

func CanonicalURLKey(raw string) string {
	s := strings.TrimSpace(raw)
	for len(s) > 8 && strings.HasSuffix(s, "/") {
		s = s[:len(s)-1]
	}
	return strings.ToLower(s)
}

func DuplicateURLKeys(nodes []SyncNode) map[string]bool {
	counts := map[string]int{}
	for _, b := range FlattenBookmarks(nodes) {
		counts[CanonicalURLKey(b.URL)]++
	}
	dups := map[string]bool{}
	for k, v := range counts {
		if v > 1 {
			dups[k] = true
		}
	}
	return dups
}

func ExistingURLKeys(nodes []SyncNode) map[string]bool {
	keys := map[string]bool{}
	for _, b := range FlattenBookmarks(nodes) {
		keys[CanonicalURLKey(b.URL)] = true
	}
	return keys
}

func DefaultFolderPath(nodes []SyncNode) string {
	paths := FlattenFolderPaths(nodes)
	for _, p := range paths {
		lower := strings.ToLower(p)
		if strings.Contains(p, "书签栏") || strings.Contains(lower, "bookmarks bar") {
			return p
		}
	}
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

// SuggestFolder recommends the folder where bookmarks from the same host/domain are most commonly stored.
func SuggestFolder(rawURL string, nodes []SyncNode) string {
	targetHost := BookmarkItem{URL: rawURL}.Host()
	if targetHost == "" {
		return DefaultFolderPath(nodes)
	}
	targetRoot := rootDomain(targetHost)
	scores := map[string]int{}
	for _, b := range FlattenBookmarks(nodes) {
		if b.FolderPath == "" {
			continue
		}
		h := b.Host()
		if h == targetHost {
			scores[b.FolderPath] += 3
		} else if targetRoot != "" && rootDomain(h) == targetRoot {
			scores[b.FolderPath]++
		}
	}
	bestPath := ""
	bestScore := 0
	for p, s := range scores {
		if s > bestScore || (s == bestScore && p < bestPath) {
			bestPath = p
			bestScore = s
		}
	}
	if bestPath != "" {
		return bestPath
	}
	return DefaultFolderPath(nodes)
}

func rootDomain(host string) string {
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return host
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

// ComputeContentHash computes SHA-256 of JSON-serialized nodes, matching GistBookmarkSync's skip-upload check.
// canonicalNodes builds a deterministic, ID-independent representation of the
// bookmark tree so two devices holding the exact same folders/bookmarks always
// hash identically regardless of local UUIDs, nil vs empty slices, or ordering.
func canonicalizeNodes(nodes []SyncNode) []map[string]any {
	out := make([]map[string]any, 0, len(nodes))
	for _, n := range nodes {
		if n.IsBookmark() {
			out = append(out, map[string]any{
				"k": "b",
				"t": strings.TrimSpace(n.Title),
				"u": strings.TrimSpace(n.URL),
			})
		} else if n.IsFolder() {
			out = append(out, map[string]any{
				"k": "f",
				"t": strings.TrimSpace(n.Title),
				"c": canonicalizeNodes(n.Children),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ki, _ := out[i]["k"].(string)
		kj, _ := out[j]["k"].(string)
		if ki != kj {
			return ki < kj
		}
		ti, _ := out[i]["t"].(string)
		tj, _ := out[j]["t"].(string)
		if ti != tj {
			return ti < tj
		}
		ui, _ := out[i]["u"].(string)
		uj, _ := out[j]["u"].(string)
		return ui < uj
	})
	return out
}

func ComputeContentHash(nodes []SyncNode) (string, error) {
	b, err := json.Marshal(canonicalizeNodes(nodes))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// MergeNodeLists matches GistBookmarkSync's mergeNodeLists: URL dedupe, recursive folder merge by normalized title.
func MergeNodeLists(localNodes, remoteNodes []SyncNode) []SyncNode {
	result := make([]SyncNode, 0, len(localNodes))
	index := make(map[string]int, len(localNodes))

	for _, n := range CloneNodes(localNodes) {
		if n.ID == "" {
			n.ID = NewID()
		}
		key := nodeKey(n)
		index[key] = len(result)
		result = append(result, n)
	}
	for _, n := range CloneNodes(remoteNodes) {
		if n.ID == "" {
			n.ID = NewID()
		}
		key := nodeKey(n)
		existingIdx, ok := index[key]
		if !ok {
			index[key] = len(result)
			result = append(result, n)
			continue
		}
		if n.IsFolder() && result[existingIdx].IsFolder() {
			result[existingIdx].Children = MergeNodeLists(result[existingIdx].Children, n.Children)
		}
	}
	return result
}

func nodeKey(n SyncNode) string {
	if n.IsBookmark() {
		return "url:" + n.URL
	}
	return "folder:" + strings.TrimSpace(n.Title)
}

func Diff(current, target []SyncNode) BookmarkDiff {
	curMap := map[string]BookmarkItem{}
	for _, b := range FlattenBookmarks(current) {
		k := CanonicalURLKey(b.URL)
		if _, ok := curMap[k]; !ok {
			curMap[k] = b
		}
	}
	tgtMap := map[string]BookmarkItem{}
	for _, b := range FlattenBookmarks(target) {
		k := CanonicalURLKey(b.URL)
		if _, ok := tgtMap[k]; !ok {
			tgtMap[k] = b
		}
	}

	var diff BookmarkDiff
	for k, tItem := range tgtMap {
		if cItem, ok := curMap[k]; ok {
			if cItem.FolderPath != tItem.FolderPath {
				from := cItem.FolderPath
				if from == "" {
					from = "根目录"
				}
				to := tItem.FolderPath
				if to == "" {
					to = "根目录"
				}
				diff.Moved = append(diff.Moved, MovedBookmark{
					Title:      tItem.Title,
					URL:        tItem.URL,
					FromFolder: from,
					ToFolder:   to,
				})
			}
		} else {
			diff.Added = append(diff.Added, tItem)
		}
	}
	for k, cItem := range curMap {
		if _, ok := tgtMap[k]; !ok {
			diff.Removed = append(diff.Removed, cItem)
		}
	}
	sort.Slice(diff.Added, func(i, j int) bool { return diff.Added[i].Title < diff.Added[j].Title })
	sort.Slice(diff.Removed, func(i, j int) bool { return diff.Removed[i].Title < diff.Removed[j].Title })
	sort.Slice(diff.Moved, func(i, j int) bool { return diff.Moved[i].Title < diff.Moved[j].Title })
	return diff
}

func SplitFolderPath(path string) []string {
	var parts []string
	for _, p := range strings.Split(path, "/") {
		t := strings.TrimSpace(p)
		if t != "" {
			parts = append(parts, t)
		}
	}
	return parts
}

func AddBookmark(nodes *[]SyncNode, title, rawURL, folderPath string) BookmarkItem {
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = FallbackTitle(rawURL)
	}
	node := SyncNode{ID: NewID(), Title: cleanTitle, URL: rawURL}
	comps := SplitFolderPath(folderPath)
	insertNode(nodes, node, comps)
	return BookmarkItem{
		ID:               node.ID,
		Title:            cleanTitle,
		URL:              rawURL,
		FolderComponents: comps,
		FolderPath:       strings.Join(comps, " / "),
	}
}

func UpdateBookmark(nodes *[]SyncNode, id, newTitle, newURL, newFolderPath string) bool {
	removed, ok := removeNodeByID(nodes, id)
	if !ok || !removed.IsBookmark() {
		return false
	}
	cleanTitle := strings.TrimSpace(newTitle)
	if cleanTitle == "" {
		cleanTitle = FallbackTitle(newURL)
	}
	updated := SyncNode{ID: removed.ID, Title: cleanTitle, URL: newURL}
	insertNode(nodes, updated, SplitFolderPath(newFolderPath))
	return true
}

func MoveBookmark(nodes *[]SyncNode, id, toFolderPath string) bool {
	removed, ok := removeNodeByID(nodes, id)
	if !ok || !removed.IsBookmark() {
		return false
	}
	insertNode(nodes, removed, SplitFolderPath(toFolderPath))
	return true
}

func RemoveBookmark(nodes *[]SyncNode, id string) bool {
	_, ok := removeNodeByID(nodes, id)
	return ok
}

// FilterTombstones removes any bookmark or folder marked deleted in local tombstones
// so pull-before-push merging never resurrects a deleted item.
func FilterTombstones(nodes []SyncNode, delURLs, delFolders map[string]time.Time) []SyncNode {
	if len(delURLs) == 0 && len(delFolders) == 0 {
		return nodes
	}
	return filterTombstonesRec(nodes, "", delURLs, delFolders)
}

func filterTombstonesRec(nodes []SyncNode, prefix string, delURLs, delFolders map[string]time.Time) []SyncNode {
	out := make([]SyncNode, 0, len(nodes))
	for _, n := range nodes {
		if n.IsBookmark() {
			if _, dead := delURLs[CanonicalURLKey(n.URL)]; dead {
				continue
			}
			out = append(out, n)
			continue
		}
		fullPath := strings.TrimSpace(n.Title)
		if prefix != "" {
			fullPath = prefix + " / " + fullPath
		}
		if _, dead := delFolders[fullPath]; dead {
			continue
		}
		cp := n
		cp.Children = filterTombstonesRec(n.Children, fullPath, delURLs, delFolders)
		out = append(out, cp)
	}
	return out
}

func EnsureFolder(nodes *[]SyncNode, path string) {
	comps := SplitFolderPath(path)
	if len(comps) == 0 {
		return
	}
	ensureFolderRec(nodes, comps)
}

func RenameFolder(nodes *[]SyncNode, path, newName string) bool {
	comps := SplitFolderPath(path)
	clean := strings.TrimSpace(newName)
	if len(comps) == 0 || clean == "" {
		return false
	}
	return renameFolderRec(nodes, comps, clean)
}

func DeleteFolder(nodes *[]SyncNode, path string) bool {
	comps := SplitFolderPath(path)
	if len(comps) == 0 {
		return false
	}
	return deleteFolderRec(nodes, comps)
}

func insertNode(nodes *[]SyncNode, node SyncNode, comps []string) {
	if len(comps) == 0 {
		*nodes = append([]SyncNode{node}, *nodes...)
		return
	}
	head := comps[0]
	for i := range *nodes {
		if (*nodes)[i].IsFolder() && strings.TrimSpace((*nodes)[i].Title) == head {
			insertNode(&(*nodes)[i].Children, node, comps[1:])
			return
		}
	}
	newFolder := SyncNode{ID: NewID(), Title: head, Children: []SyncNode{}}
	insertNode(&newFolder.Children, node, comps[1:])
	*nodes = append(*nodes, newFolder)
}

func ensureFolderRec(nodes *[]SyncNode, comps []string) {
	if len(comps) == 0 {
		return
	}
	head := comps[0]
	for i := range *nodes {
		if (*nodes)[i].IsFolder() && strings.TrimSpace((*nodes)[i].Title) == head {
			ensureFolderRec(&(*nodes)[i].Children, comps[1:])
			return
		}
	}
	newFolder := SyncNode{ID: NewID(), Title: head, Children: []SyncNode{}}
	ensureFolderRec(&newFolder.Children, comps[1:])
	*nodes = append(*nodes, newFolder)
}

func removeNodeByID(nodes *[]SyncNode, id string) (SyncNode, bool) {
	list := *nodes
	for i := range list {
		if list[i].ID == id {
			removed := list[i]
			*nodes = append(list[:i], list[i+1:]...)
			return removed, true
		}
		if list[i].IsFolder() {
			if removed, ok := removeNodeByID(&list[i].Children, id); ok {
				return removed, true
			}
		}
	}
	return SyncNode{}, false
}

func renameFolderRec(nodes *[]SyncNode, comps []string, newName string) bool {
	head := comps[0]
	for i := range *nodes {
		if (*nodes)[i].IsFolder() && strings.TrimSpace((*nodes)[i].Title) == head {
			if len(comps) == 1 {
				(*nodes)[i].Title = newName
				return true
			}
			return renameFolderRec(&(*nodes)[i].Children, comps[1:], newName)
		}
	}
	return false
}

func deleteFolderRec(nodes *[]SyncNode, comps []string) bool {
	list := *nodes
	head := comps[0]
	for i := range list {
		if list[i].IsFolder() && strings.TrimSpace(list[i].Title) == head {
			if len(comps) == 1 {
				*nodes = append(list[:i], list[i+1:]...)
				return true
			}
			return deleteFolderRec(&list[i].Children, comps[1:])
		}
	}
	return false
}
