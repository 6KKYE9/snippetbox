package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Snippet 表示一条保存的代码片段或命令速查。
type Snippet struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Lang    string    `json:"lang"` // 语言/类型，如 go/bash/markdown
	Tags    []string  `json:"tags"`
	Content string    `json:"content"`
	Note    string    `json:"note"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// Data 是持久化到磁盘的数据结构。
type Data struct {
	Snippets []Snippet `json:"snippets"`
}

// Store 负责数据的加载、保存与查询。
type Store struct {
	mu      sync.Mutex
	path    string
	data    Data
	idIndex map[string]int // ID → 切片下标，加速精确查找
}

// New 在给定目录创建/打开存储文件 snippets.json。
// 若 dir 为空，依次使用环境变量 SNIPPETBOX_HOME、用户主目录下的 .snippetbox。
func New(dir string) (*Store, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		if env := strings.TrimSpace(os.Getenv("SNIPPETBOX_HOME")); env != "" {
			dir = env
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			dir = filepath.Join(home, ".snippetbox")
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "snippets.json")
	s := &Store{path: path}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	b, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.data = Data{}
			s.buildIndex()
			return nil
		}
		return err
	}
	if len(b) == 0 {
		s.data = Data{}
		s.buildIndex()
		return nil
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return err
	}
	s.buildIndex()
	return nil
}

func (s *Store) buildIndex() {
	s.idIndex = make(map[string]int, len(s.data.Snippets))
	for i, t := range s.data.Snippets {
		s.idIndex[t.ID] = i
	}
}

func (s *Store) save() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	// 先写同目录临时文件，再原子改名覆盖，避免写到一半崩溃把库弄坏
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, "snippets-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		// 改名失败（极端情况，如跨设备），退而求其次直接覆盖写
		if werr := os.WriteFile(s.path, b, 0o644); werr != nil {
			os.Remove(tmpName)
			return werr
		}
		os.Remove(tmpName)
	}
	s.buildIndex()
	return nil
}

// Add 新增一条片段并返回它。
func (s *Store) Add(title, lang string, tags []string, content, note string) Snippet {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	rec := Snippet{
		ID:      newID(),
		Title:   title,
		Lang:    lang,
		Tags:    tags,
		Content: content,
		Note:    note,
		Created: now,
		Updated: now,
	}
	s.data.Snippets = append(s.data.Snippets, rec)
	_ = s.save()
	return rec
}

// List 返回按更新时间降序的全部片段。
func (s *Store) List() []Snippet {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Snippet, len(s.data.Snippets))
	copy(out, s.data.Snippets)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Updated.After(out[j].Updated)
	})
	return out
}

// Duplicates 找出内容完全相同的片段，按内容哈希分组。
// 返回的是"重复组"列表，每组至少 2 条；方便清理收藏里重复存的片段。
func (s *Store) Duplicates() [][]Snippet {
	s.mu.Lock()
	defer s.mu.Unlock()
	groups := map[string][]Snippet{}
	for _, t := range s.data.Snippets {
		h := sha256.Sum256([]byte(t.Content))
		key := fmt.Sprintf("%x", h)
		groups[key] = append(groups[key], t)
	}
	var out [][]Snippet
	for _, g := range groups {
		if len(g) > 1 {
			out = append(out, g)
		}
	}
	return out
}

// PurgeDuplicates 把重复组里多余的删掉，每组只留最新更新的那条。
// 返回删掉的数量，方便提示用户清理了多少。
func (s *Store) PurgeDuplicates() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 先按更新时间降序，这样每组"第一个"就是最新那条
	ordered := make([]Snippet, len(s.data.Snippets))
	copy(ordered, s.data.Snippets)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].Updated.After(ordered[j].Updated)
	})
	keep := map[string]string{} // 内容哈希 -> 保留的 ID
	var remained []Snippet
	removed := 0
	for _, t := range ordered {
		h := sha256.Sum256([]byte(t.Content))
		key := fmt.Sprintf("%x", h)
		if _, ok := keep[key]; ok {
			// 同内容已留过最新那条，这条删掉
			removed++
			continue
		}
		keep[key] = t.ID
		remained = append(remained, t)
	}
	if removed == 0 {
		return 0
	}
	s.data.Snippets = remained
	_ = s.save()
	return removed
}

// Get 按 ID 查找，支持前缀匹配（输入 ID 前几位即可）。精确命中走索引。
func (s *Store) Get(id string) (Snippet, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx, ok := s.idIndex[id]; ok {
		return s.data.Snippets[idx], true
	}
	for _, t := range s.data.Snippets {
		if strings.HasPrefix(t.ID, id) {
			return t, true
		}
	}
	return Snippet{}, false
}

// CountPrefix 返回以 id 为前缀的片段数量。用于判断前缀是否有歧义。
func (s *Store) CountPrefix(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		return 0
	}
	n := 0
	for _, t := range s.data.Snippets {
		if strings.HasPrefix(t.ID, id) {
			n++
		}
	}
	return n
}

// GetMany 按 ID（或前缀）批量查找，返回找到的片段；miss 返回未匹配到的原始输入。
func (s *Store) GetMany(ids []string) (found []Snippet, miss []string) {
	for _, id := range ids {
		if t, ok := s.Get(id); ok {
			found = append(found, t)
		} else {
			miss = append(miss, id)
		}
	}
	return
}

// DeleteMany 批量删除，支持前缀匹配。若前缀匹配到多条则跳过（避免误删），
// 返回 (成功删除数, 因歧义跳过的数量)。
func (s *Store) DeleteMany(ids []string) (deleted, ambiguous int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		// 先精确匹配
		exact := -1
		for i, t := range s.data.Snippets {
			if t.ID == id {
				exact = i
				break
			}
		}
		if exact >= 0 {
			s.data.Snippets = append(s.data.Snippets[:exact], s.data.Snippets[exact+1:]...)
			deleted++
			continue
		}
		// 精确没找到，试试前缀匹配——但得确保只命中一条
		hit := -1
		multi := false
		for i, t := range s.data.Snippets {
			if strings.HasPrefix(t.ID, id) {
				if hit >= 0 {
					multi = true
					break
				}
				hit = i
			}
		}
		if multi {
			ambiguous++
			continue
		}
		if hit >= 0 {
			s.data.Snippets = append(s.data.Snippets[:hit], s.data.Snippets[hit+1:]...)
			deleted++
		}
	}
	if deleted > 0 {
		_ = s.save()
	}
	return
}

// DeleteAll 清空全部片段，返回删除数量。
func (s *Store) DeleteAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.data.Snippets)
	s.data = Data{}
	_ = s.save()
	return n
}

// AllLangs 返回所有出现过的语言（去重，按出现次数降序）。
func (s *Store) AllLangs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := map[string]int{}
	for _, t := range s.data.Snippets {
		l := t.Lang
		if l == "" {
			l = "(未分类)"
		}
		count[l]++
	}
	out := make([]string, 0, len(count))
	for k := range count {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		return count[out[i]] > count[out[j]]
	})
	return out
}

// LangCount 返回每个语言对应的片段数量。
func (s *Store) LangCount() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := map[string]int{}
	for _, t := range s.data.Snippets {
		l := t.Lang
		if l == "" {
			l = "(未分类)"
		}
		count[l]++
	}
	return count
}

// Search 按关键字（标题/内容/备注/语言）、标签与语言筛选。
func (s *Store) Search(q string, tag string, lang string) []Snippet {
	all := s.List()
	var out []Snippet
	for _, t := range all {
		if lang != "" && !strings.EqualFold(t.Lang, lang) {
			continue
		}
		if tag != "" && !hasTag(t.Tags, tag) {
			continue
		}
		if q != "" {
			lowerQ := strings.ToLower(q)
			hay := strings.ToLower(t.Title + " " + t.Content + " " + t.Note + " " + t.Lang)
			if !strings.Contains(hay, lowerQ) {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

// Update 修改一条已有片段。支持前缀匹配。传入空字符串表示不改该项；tags 为 nil 不改标签。
func (s *Store) Update(id, title, lang, content, note string, tags []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 先精确
	for i := range s.data.Snippets {
		if s.data.Snippets[i].ID == id {
			applyUpdate(&s.data.Snippets[i], title, lang, content, note, tags)
			_ = s.save()
			return true
		}
	}
	// 再前缀（得只有一条命中才算）
	hit := -1
	for i := range s.data.Snippets {
		if strings.HasPrefix(s.data.Snippets[i].ID, id) {
			if hit >= 0 {
				return false // 多条命中，不敢随便改
			}
			hit = i
		}
	}
	if hit < 0 {
		return false
	}
	applyUpdate(&s.data.Snippets[hit], title, lang, content, note, tags)
	_ = s.save()
	return true
}

func applyUpdate(t *Snippet, title, lang, content, note string, tags []string) {
	if title != "" {
		t.Title = title
	}
	if lang != "" {
		t.Lang = lang
	}
	if content != "" {
		t.Content = content
	}
	if note != "" {
		t.Note = note
	}
	if tags != nil {
		t.Tags = tags
	}
	t.Updated = time.Now()
}

// Delete 删除一条片段。
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, t := range s.data.Snippets {
		if t.ID == id {
			s.data.Snippets = append(s.data.Snippets[:i], s.data.Snippets[i+1:]...)
			_ = s.save()
			return true
		}
	}
	return false
}

// AllTags 返回所有出现过的标签（去重，按出现次数降序）。
func (s *Store) AllTags() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := map[string]int{}
	for _, t := range s.data.Snippets {
		for _, tg := range t.Tags {
			count[tg]++
		}
	}
	out := make([]string, 0, len(count))
	for k := range count {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		return count[out[i]] > count[out[j]]
	})
	return out
}

// ExportJSON 将所有片段导出为 JSON 文件。
func (s *Store) ExportJSON(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.MarshalIndent(s.data.Snippets, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Random 从当前片段中随机抽取一条。可选 lang/tag 用于先筛选再抽取。
// 没有任何片段时返回 false。
func (s *Store) Random(lang, tag string) (Snippet, bool) {
	pool := s.List()
	var filtered []Snippet
	for _, t := range pool {
		if lang != "" && !strings.EqualFold(t.Lang, lang) {
			continue
		}
		if tag != "" && !hasTag(t.Tags, tag) {
			continue
		}
		filtered = append(filtered, t)
	}
	if len(filtered) == 0 {
		return Snippet{}, false
	}
	return filtered[randInt(len(filtered))], true
}

// randInt 返回 [0, n) 的密码学安全随机整数，用 rejection sampling 避免模偏差。
func randInt(n int) int {
	if n <= 0 {
		return 0
	}
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		max := uint32(n)
		// 拒绝超过均匀分布边界的值，避免最后一段不均匀
		limit := (mathMaxUint32 / max) * max
		v := binary.LittleEndian.Uint32(b[:])
		if v < limit {
			return int(v % max)
		}
	}
	// 随机数取不到或被拒绝，用纳秒兜底（精度虽差，但至少不会 panic）
	return int(time.Now().Nanosecond() % n)
}

// ImportJSON 从 JSON 文件批量导入片段，ID 撞车的跳过，剩下的追加进去。
// 返回 (导入成功数, 跳过数, 错误)。
func (s *Store) ImportJSON(path string) (imported, skipped int, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}
	var items []Snippet
	if err := json.Unmarshal(b, &items); err != nil {
		return 0, 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exist := map[string]bool{}
	for _, t := range s.data.Snippets {
		exist[t.ID] = true
	}
	for _, it := range items {
		if it.ID == "" || exist[it.ID] {
			skipped++
			continue
		}
		if it.Created.IsZero() {
			it.Created = time.Now()
		}
		if it.Updated.IsZero() {
			it.Updated = it.Created
		}
		s.data.Snippets = append(s.data.Snippets, it)
		exist[it.ID] = true
		imported++
	}
	if imported > 0 {
		_ = s.save()
	}
	return imported, skipped, nil
}

// Reset 清空全部片段。
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = Data{}
	return s.save()
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if t == want {
			return true
		}
	}
	return false
}

// idSeq 是进程内自增序号，时间戳相同时用它兜底，避免出现重复 ID。
var idSeq uint64

const mathMaxUint32 = 1<<32 - 1

func newID() string {
	idSeq++
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return time.Now().Format("20060102150405") + fmt.Sprintf("%x", b) + fmt.Sprintf("%d", idSeq)
	}
	// 极端情况随机数取不到，用时间戳+纳秒+序号凑一个唯一串
	return time.Now().Format("20060102150405") + fmt.Sprintf("%d", time.Now().Nanosecond()) + fmt.Sprintf("%d", idSeq)
}
