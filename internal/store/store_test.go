package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 用临时目录建一个空存储，避免污染真实数据。
func tmpStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestPurgeKeepsNewest 验证 purge 后每组留下的是最新更新的那条，而不是原始列表第一条。
func TestPurgeKeepsNewest(t *testing.T) {
	s := tmpStore(t)
	old := time.Now().Add(-time.Hour)
	newer := time.Now()
	// 故意把"旧的那条"放在前面，"新的"放后面，验证留下的不是第一条
	s.data.Snippets = []Snippet{
		{ID: "1", Title: "旧", Content: "same", Created: old, Updated: old},
		{ID: "2", Title: "新", Content: "same", Created: newer, Updated: newer},
	}
	removed := s.PurgeDuplicates()
	if removed != 1 {
		t.Fatalf("应删 1 条，实际 %d", removed)
	}
	if len(s.data.Snippets) != 1 || s.data.Snippets[0].ID != "2" {
		t.Fatalf("应保留最新那条(ID=2)，实际 %+v", s.data.Snippets)
	}
}

// TestNewIDUnique 高频生成也应不重复。
func TestNewIDUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 5000; i++ {
		id := newID()
		if seen[id] {
			t.Fatalf("ID 重复: %s", id)
		}
		seen[id] = true
	}
}

// TestSaveAtomicReload 验证写入后能原样读回。
func TestSaveAtomicReload(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.Add("标题", "go", []string{"t"}, "内容", "备注")
	// 重新打开同一文件，数据应还在
	s2, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.List()) != 1 {
		t.Fatalf("重载后应有 1 条，实际 %d", len(s2.List()))
	}
	if _, err := filepath.Abs(s.path); err != nil {
		t.Fatal(err)
	}
}

// TestImportJSONSkipsDuplicateID 验证导入时 ID 撞车的会被跳过。
func TestImportJSONSkipsDuplicateID(t *testing.T) {
	s := tmpStore(t)
	r1 := s.Add("a", "go", nil, "x", "")
	// 先导出一条，这条的 ID 和库里的撞车
	s2 := tmpStore(t)
	r2 := s2.Add("b", "go", nil, "y", "")
	dir := t.TempDir()
	// 构造一个 JSON 文件：第一个 ID 和库里撞，第二个是新 ID
	imp := []Snippet{
		{ID: r1.ID, Title: "撞车片段", Content: "dup"},
		{ID: r2.ID, Title: "新片段", Content: "new", Created: time.Now(), Updated: time.Now()},
	}
	b, err := json.Marshal(imp)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "import.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	imported, skipped, err := s.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if imported != 1 {
		t.Fatalf("应导入 1 条新片段，实际 %d", imported)
	}
	if skipped != 1 {
		t.Fatalf("应跳过 1 条撞车片段，实际 %d", skipped)
	}
}

// TestUpdateEmptyKeepsOld 验证 Update 传空字符串时不覆盖旧值。
func TestUpdateEmptyKeepsOld(t *testing.T) {
	s := tmpStore(t)
	rec := s.Add("原标题", "go", nil, "原内容", "")
	ok := s.Update(rec.ID, "", "", "", "", nil)
	if !ok {
		t.Fatal("应更新成功")
	}
	got, found := s.Get(rec.ID)
	if !found || got.Title != "原标题" || got.Content != "原内容" {
		t.Fatalf("空字段不应覆盖旧值: %+v", got)
	}
}

func TestGetExactAndPrefix(t *testing.T) {
	s := tmpStore(t)
	r1 := s.Add("a", "go", nil, "x", "")
	r2 := s.Add("b", "go", nil, "y", "")
	// 精确匹配
	got, ok := s.Get(r1.ID)
	if !ok || got.ID != r1.ID {
		t.Fatalf("精确匹配失败: ok=%v id=%s", ok, got.ID)
	}
	// 前缀匹配：用时间戳+前几位随机 hex 凑成唯一前缀
	pref := r2.ID[:20]
	got, ok = s.Get(pref)
	if !ok || got.ID != r2.ID {
		t.Fatalf("前缀匹配失败: ok=%v id=%s prefix=%s", ok, got.ID, pref)
	}
}

func TestDeleteManyExactAndPrefix(t *testing.T) {
	s := tmpStore(t)
	r1 := s.Add("a", "go", nil, "x", "")
	r2 := s.Add("b", "go", nil, "y", "")
	// 精确删除
	n, amb := s.DeleteMany([]string{r1.ID})
	if n != 1 || amb != 0 {
		t.Fatalf("精确删除应成功: n=%d amb=%d", n, amb)
	}
	if _, ok := s.Get(r1.ID); ok {
		t.Fatal("r1 应已被删除")
	}
	// 前缀删除（时间戳+部分 hex）
	pref := r2.ID[:20]
	n, amb = s.DeleteMany([]string{pref})
	if n != 1 || amb != 0 {
		t.Fatalf("前缀删除应成功: n=%d amb=%d", n, amb)
	}
	if _, ok := s.Get(r2.ID); ok {
		t.Fatal("r2 应已被删除")
	}
}

func TestDeleteManyAmbiguousPrefix(t *testing.T) {
	s := tmpStore(t)
	// 两个 ID 前 8 位相同，人为构造
	r1 := s.Add("a", "go", nil, "x", "")
	r2 := s.Add("b", "go", nil, "y", "")
	common := r1.ID[:8]
	// 把 r2.ID 也改成相同前缀开头
	s.mu.Lock()
	for i := range s.data.Snippets {
		if s.data.Snippets[i].ID == r2.ID {
			s.data.Snippets[i].ID = common + "zzzz"
			r2.ID = s.data.Snippets[i].ID
		}
	}
	s.mu.Unlock()
	n, amb := s.DeleteMany([]string{common})
	if n != 0 || amb != 1 {
		t.Fatalf("歧义前缀应拒绝删除: n=%d amb=%d", n, amb)
	}
	// 两个片段都还在
	_, ok1 := s.Get(r1.ID)
	_, ok2 := s.Get(r2.ID)
	if !ok1 || !ok2 {
		t.Fatal("歧义前缀不应删除任何片段")
	}
	// 更长的精确 ID 仍可删除
	n, amb = s.DeleteMany([]string{r1.ID})
	if n != 1 {
		t.Fatalf("完整 ID 应可删除: n=%d", n)
	}
}

func TestUpdatePrefixMatch(t *testing.T) {
	s := tmpStore(t)
	r := s.Add("原", "bash", nil, "curl x", "")
	prefix := r.ID[:8]
	ok := s.Update(prefix, "新标题", "", "", "", nil)
	if !ok {
		t.Fatal("前缀匹配更新应成功")
	}
	got, _ := s.Get(r.ID)
	if got.Title != "新标题" {
		t.Fatalf("标题应为 新标题，实际 %q", got.Title)
	}
	// 内容不应被空值覆盖
	if got.Content != "curl x" {
		t.Fatalf("内容应保留原值，实际 %q", got.Content)
	}
}

func TestUpdateAmbiguousPrefix(t *testing.T) {
	s := tmpStore(t)
	r1 := s.Add("a", "go", nil, "x", "")
	r2 := s.Add("b", "go", nil, "y", "")
	common := r1.ID[:8]
	s.mu.Lock()
	for i := range s.data.Snippets {
		if s.data.Snippets[i].ID == r2.ID {
			s.data.Snippets[i].ID = common + "9999"
		}
	}
	s.mu.Unlock()
	ok := s.Update(common, "新", "", "", "", nil)
	if ok {
		t.Fatal("歧义前缀应拒绝更新")
	}
}

func TestSearch(t *testing.T) {
	s := tmpStore(t)
	s.Add("排序算法", "go", []string{"algo"}, "快速排序实现", "经典算法")
	s.Add("git撤销", "bash", []string{"git"}, "git reset --soft", "")
	s.Add("docker命令", "bash", []string{"ops", "docker"}, "docker ps -a", "运维常用")
	// 关键字搜索
	r := s.Search("排序", "", "")
	if len(r) != 1 || r[0].Title != "排序算法" {
		t.Fatalf("关键字搜索失败: %d 条", len(r))
	}
	// 语言筛选
	r = s.Search("", "", "bash")
	if len(r) != 2 {
		t.Fatalf("语言筛选失败: %d 条", len(r))
	}
	// 标签筛选
	r = s.Search("", "algo", "")
	if len(r) != 1 || r[0].Title != "排序算法" {
		t.Fatalf("标签筛选失败: %d 条", len(r))
	}
}

func TestRandom(t *testing.T) {
	s := tmpStore(t)
	s.Add("a", "go", nil, "x", "")
	s.Add("b", "go", nil, "y", "")
	r, ok := s.Random("", "")
	if !ok {
		t.Fatal("应有随机结果")
	}
	if r.Title != "a" && r.Title != "b" {
		t.Fatalf("随机结果异常: %s", r.Title)
	}
	// 按语言筛选后随机
	r, ok = s.Random("go", "")
	if !ok || r.Lang != "go" {
		t.Fatal("筛选后随机失败")
	}
	// 不存在的条件
	_, ok = s.Random("python", "")
	if ok {
		t.Fatal("不存在的条件应返回 false")
	}
}

func TestImportExportRoundTrip(t *testing.T) {
	s := tmpStore(t)
	s.Add("a", "go", []string{"t"}, "hello", "note")
	s.Add("b", "bash", nil, "world", "")
	dir := t.TempDir()
	exp := filepath.Join(dir, "exp.json")
	if err := s.ExportJSON(exp); err != nil {
		t.Fatal(err)
	}
	// 新建空 store 导入
	s2 := tmpStore(t)
	imp, skip, err := s2.ImportJSON(exp)
	if err != nil {
		t.Fatal(err)
	}
	if imp != 2 || skip != 0 {
		t.Fatalf("导入应 2 成功 0 跳过: imp=%d skip=%d", imp, skip)
	}
	all := s2.List()
	if len(all) != 2 {
		t.Fatalf("导入后应有 2 条: %d", len(all))
	}
}

func TestCountPrefix(t *testing.T) {
	s := tmpStore(t)
	r1 := s.Add("a", "go", nil, "x", "")
	r2 := s.Add("b", "go", nil, "y", "")
	pref := r1.ID[:20]
	if n := s.CountPrefix(pref); n != 1 {
		t.Fatalf("%s 应匹配 1 条，实际 %d", pref, n)
	}
	if n := s.CountPrefix(""); n != 0 {
		t.Fatalf("空串应返回 0，实际 %d", n)
	}
	_ = r2
}

func TestDeleteReturnsFalseForMissing(t *testing.T) {
	s := tmpStore(t)
	if s.Delete("不存在的ID") {
		t.Fatal("删除不存在的 ID 应返回 false")
	}
}

func TestAddUpdatesTimestamp(t *testing.T) {
	s := tmpStore(t)
	before := time.Now()
	r := s.Add("t", "go", nil, "c", "")
	if r.Created.Before(before) {
		t.Fatal("创建时间不应早于调用前")
	}
	if r.Updated.Before(r.Created) {
		t.Fatal("更新时间不应早于创建时间")
	}
}

func TestClearTags(t *testing.T) {
	s := tmpStore(t)
	r := s.Add("带标签", "go", []string{"a", "b"}, "x", "")
	// 传空切片（不是 nil）应该清空全部标签
	ok := s.Update(r.ID, "", "", "", "", []string{})
	if !ok {
		t.Fatal("应更新成功")
	}
	got, _ := s.Get(r.ID)
	if len(got.Tags) != 0 {
		t.Fatalf("标签应被清空，实际 %v", got.Tags)
	}
	// 传 nil 则不动标签
	ok = s.Update(r.ID, "", "", "", "", nil)
	if !ok {
		t.Fatal("应更新成功")
	}
	// 没改动，仍是空的
	got, _ = s.Get(r.ID)
	if len(got.Tags) != 0 {
		t.Fatalf("标签应仍为空，实际 %v", got.Tags)
	}
}

func TestGetUsesIndex(t *testing.T) {
	s := tmpStore(t)
	// 塞 100 条，验证索引正常
	for i := 0; i < 100; i++ {
		s.Add("x", "go", nil, "y", "")
	}
	target := "special-id-for-index-test"
	// 直接塞一条进去跳过 save，手动触发 index 重建
	s.mu.Lock()
	s.data.Snippets = append(s.data.Snippets, Snippet{
		ID: target, Title: "indexed", Content: "ok",
		Created: time.Now(), Updated: time.Now(),
	})
	s.buildIndex()
	s.mu.Unlock()
	got, ok := s.Get(target)
	if !ok || got.Title != "indexed" {
		t.Fatalf("索引查找失败: ok=%v title=%s", ok, got.Title)
	}
}
