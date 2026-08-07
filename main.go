package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"snippetbox/internal/store"
	"snippetbox/internal/ui"
)

const usage = `SnippetBox - 本地代码片段与命令速查

用法:
  snippetbox <命令> [参数]

命令:
  save    保存片段         snippetbox save -title "快速排序" -lang go -tag algo -c 'fmt.Println(1)'
  search  搜索片段         snippetbox search -q sort | snippetbox search -tag algo | snippetbox search -lang go
  list    列出全部         snippetbox list
  show    查看详情         snippetbox show <id>
  cat     打印内容到终端   snippetbox cat <id>   （便于管道给其它程序）
  copy    复制到剪贴板     snippetbox copy <id>
  edit    修改片段         snippetbox edit <id> -title "新标题" -tag a -tag b
  rm      删除片段         snippetbox rm <id> [id2 id3 ...] | snippetbox rm --all --yes
  tags    查看所有标签     snippetbox tags
  langs   查看所有语言     snippetbox langs
  count   统计片段数量     snippetbox count
  stats   片段分布统计     snippetbox stats
  duplicates 找重复片段    snippetbox duplicates
  purge    清掉重复片段     snippetbox purge   （每组只留一条）
  random  随机抽一条       snippetbox random [-lang go] [-tag algo]
  recent  最近保存的片段   snippetbox recent [-n 10]
  import  从 JSON 批量导入 snippetbox import -f snippets.json
  export  导出 JSON        snippetbox export -o snippets.json
  reset   清空全部         snippetbox reset --yes
  help    显示帮助

说明:
  - 所有命令的 <id> 均支持前缀匹配，输入 ID 前几位即可。
  - save 的 -c/--content 可用单引号包裹多行；也可从管道读取：
      cat code.go | snippetbox save -title demo -lang go
  - 标签可重复指定：-tag a -tag b ，或以 | 分隔：-tag "a|b"

示例:
  snippetbox save -title "git 撤销提交" -lang bash -tag git -c 'git reset --soft HEAD~1'
  snippetbox search -q reset
  snippetbox cat <id> | pbcopy
  snippetbox rm --all --yes
`

func main() {
	if len(os.Args) < 2 {
		ui.Header()
		fmt.Print(usage)
		return
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	st, err := store.New("")
	if err != nil {
		ui.Error("无法打开数据存储: " + err.Error())
		os.Exit(1)
	}

	switch cmd {
	case "save":
		cmdSave(st, args)
	case "search":
		cmdSearch(st, args)
	case "list":
		ui.Table(st.List())
	case "show":
		cmdShow(st, args)
	case "cat":
		cmdCat(st, args)
	case "copy":
		cmdCopy(st, args)
	case "edit":
		cmdEdit(st, args)
	case "rm":
		cmdRm(st, args)
	case "tags":
		printTags(st.AllTags())
	case "langs":
		printLangs(st)
	case "count":
		cmdCount(st)
	case "stats":
		cmdStats(st)
	case "duplicates":
		cmdDuplicates(st)
	case "purge":
		cmdPurge(st)
	case "random":
		cmdRandom(st, args)
	case "recent":
		cmdRecent(st, args)
	case "import":
		cmdImport(st, args)
	case "export":
		cmdExport(st, args)
	case "reset":
		cmdReset(st, args)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		ui.Error("未知命令: " + cmd)
		fmt.Print(usage)
		os.Exit(1)
	}
}

// stringSlice 是可重复使用的 flag 值（如 -tag a -tag b）。
type stringSlice []string

func (s *stringSlice) String() string     { return strings.Join(*s, ",") }
func (s *stringSlice) Set(v string) error { *s = append(*s, v); return nil }

// parseTags 解析标签：支持重复标志或 | 、 、 分隔的单个字符串。
func parseTags(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool {
		return r == '|' || r == '、' || r == ','
	}) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func cmdSave(st *store.Store, args []string) {
	fs := flag.NewFlagSet("save", flag.ExitOnError)
	title := fs.String("title", "", "标题")
	lang := fs.String("lang", "", "语言/类型，如 go/bash/markdown")
	note := fs.String("note", "", "备注")
	var tagSlice stringSlice
	fs.Var(&tagSlice, "tag", "标签，可重复或 | 分隔")
	content := fs.String("c", "", "内容（可多行）")
	_ = fs.Parse(args)

	if *title == "" {
		ui.Error("请通过 -title 指定标题")
		return
	}
	tags := parseTags(strings.Join(tagSlice, "|"))
	body := *content
	// 若未提供 -c 且标准输入是管道，则从 stdin 读取内容
	if body == "" && !isTerminal() {
		b, err := io.ReadAll(os.Stdin)
		if err == nil {
			body = strings.TrimRight(string(b), "\n")
		}
	}
	if body == "" {
		ui.Error("请通过 -c 提供内容，或用管道传入（cat file | snippetbox save ...）")
		return
	}
	rec := st.Add(*title, *lang, tags, body, *note)
	ui.Success(fmt.Sprintf("已保存: %s [%s]", rec.Title, rec.ID))
	if len(rec.Tags) > 0 {
		ui.Info("标签: " + strings.Join(rec.Tags, "、"))
	}
}

func cmdSearch(st *store.Store, args []string) {
	fs := flag.NewFlagSet("search", flag.ExitOnError)
	q := fs.String("q", "", "关键字（标题/内容/备注/语言）")
	tag := fs.String("tag", "", "按标签筛选")
	lang := fs.String("lang", "", "按语言筛选，如 go/bash")
	_ = fs.Parse(args)
	items := st.Search(*q, *tag, *lang)
	ui.Table(items)
}

func cmdShow(st *store.Store, args []string) {
	if len(args) < 1 {
		ui.Error("请提供片段 ID")
		return
	}
	s, ok := st.Get(args[0])
	if !ok {
		ui.Error("未找到片段 " + args[0])
		return
	}
	ui.Show(s)
}

func cmdCopy(st *store.Store, args []string) {
	if len(args) < 1 {
		ui.Error("请提供片段 ID")
		return
	}
	s, ok := st.Get(args[0])
	if !ok {
		ui.Error("未找到片段 " + args[0])
		return
	}
	if ui.Copy(s.Content) {
		ui.Success("已复制内容到剪贴板: " + s.Title)
	} else {
		ui.Warn("剪贴板复制失败，以下为内容：")
		fmt.Println(s.Content)
	}
}

func cmdEdit(st *store.Store, args []string) {
	if len(args) < 1 {
		ui.Error("请提供片段 ID")
		return
	}
	id := args[0]
	fs := flag.NewFlagSet("edit", flag.ExitOnError)
	title := fs.String("title", "", "新标题")
	lang := fs.String("lang", "", "新语言")
	note := fs.String("note", "", "新备注")
	content := fs.String("c", "", "新内容")
	clearTags := fs.Bool("clear-tags", false, "清空全部标签")
	var tagSlice stringSlice
	fs.Var(&tagSlice, "tag", "新标签（整体覆盖）")
	_ = fs.Parse(args[1:])
	tags := []string(nil)
	if *clearTags {
		tags = []string{}
	} else if len(tagSlice) > 0 {
		tags = parseTags(strings.Join(tagSlice, "|"))
	}
	if st.Update(id, *title, *lang, *content, *note, tags) {
		ui.Success("已更新 " + id)
	} else {
		ui.Error("未找到片段 " + id)
	}
}

func cmdCat(st *store.Store, args []string) {
	if len(args) < 1 {
		ui.Error("请提供片段 ID")
		return
	}
	s, ok := st.Get(args[0])
	if !ok {
		ui.Error("未找到片段 " + args[0])
		return
	}
	// 直接打印内容到 stdout，不加任何修饰，便于管道使用。
	fmt.Println(s.Content)
}

func cmdRm(st *store.Store, args []string) {
	fs := flag.NewFlagSet("rm", flag.ExitOnError)
	all := fs.Bool("all", false, "删除全部片段")
	yes := fs.Bool("yes", false, "确认执行，不加此参数不会删除")
	_ = fs.Parse(args)
	rest := fs.Args()

	if *all {
		if !*yes {
			ui.Warn("将删除全部片段，确认请加 --yes 参数")
			return
		}
		n := st.DeleteAll()
		ui.Success(fmt.Sprintf("已删除全部 %d 条片段", n))
		return
	}
	if len(rest) < 1 {
		ui.Error("请提供片段 ID（可一次指定多个），或使用 --all --yes 清空")
		return
	}
	_, miss := st.GetMany(rest)
	n, amb := st.DeleteMany(rest)
	if n > 0 {
		ui.Success(fmt.Sprintf("已删除 %d 条片段", n))
	}
	for _, id := range miss {
		ui.Error("未找到片段 " + id)
	}
	if amb > 0 {
		ui.Warn(fmt.Sprintf("有 %d 个前缀匹配到多条片段，不敢删——请用更长的 ID 重试", amb))
	}
}

func printTags(tags []string) {
	ui.Header()
	if len(tags) == 0 {
		ui.Info("暂无标签")
		return
	}
	ui.Info("全部标签（按使用频率）: " + strings.Join(tags, "、"))
}

func printLangs(st *store.Store) {
	ui.Header()
	langs := st.AllLangs()
	if len(langs) == 0 {
		ui.Info("暂无片段")
		return
	}
	counts := st.LangCount()
	var parts []string
	for _, l := range langs {
		parts = append(parts, fmt.Sprintf("%s (%d)", l, counts[l]))
	}
	ui.Info("全部语言（按片段数量）: " + strings.Join(parts, "、"))
}

func cmdCount(st *store.Store) {
	ui.Header()
	all := st.List()
	if len(all) == 0 {
		ui.Info("暂无片段，用 save 添加一条吧")
		return
	}
	counts := st.LangCount()
	ui.Info(fmt.Sprintf("片段总数: %d", len(all)))
	ui.Info("按语言分布:")
	for _, l := range st.AllLangs() {
		bar := strings.Repeat("█", counts[l])
		ui.Info(fmt.Sprintf("  %-12s %2d  %s%s", l, counts[l], ui.Green, bar))
	}
}

func cmdStats(st *store.Store) {
	ui.Header()
	all := st.List()
	if len(all) == 0 {
		ui.Info("暂无片段，用 save 添加一条吧")
		return
	}
	langs := st.LangCount()
	tags := map[string]int{}
	for _, s := range all {
		for _, t := range s.Tags {
			tags[t]++
		}
	}
	ui.Info(fmt.Sprintf("片段总数: %d", len(all)))
	ui.Info("按语言:")
	for _, l := range st.AllLangs() {
		ui.Info(fmt.Sprintf("  %-12s %d", l, langs[l]))
	}
	ui.Info(fmt.Sprintf("标签数: %d", len(tags)))
	// 标签按出现次数从高到低排，方便看重点
	type kv struct {
		k string
		v int
	}
	order := make([]kv, 0, len(tags))
	for k, v := range tags {
		order = append(order, kv{k, v})
	}
	sort.Slice(order, func(i, j int) bool { return order[i].v > order[j].v })
	for _, o := range order {
		ui.Info(fmt.Sprintf("  %-12s %d", o.k, o.v))
	}
}

func cmdDuplicates(st *store.Store) {
	ui.Header()
	groups := st.Duplicates()
	if len(groups) == 0 {
		ui.Info("没有发现内容重复的片段")
		return
	}
	ui.Info(fmt.Sprintf("找到 %d 组内容重复的片段：", len(groups)))
	for i, g := range groups {
		ui.Info(fmt.Sprintf("  第 %d 组（%d 条）：", i+1, len(g)))
		for _, s := range g {
			ui.Info(fmt.Sprintf("    %s  %s", s.ID, s.Title))
		}
	}
	ui.Info("可用 rm <id...> 删掉多余的那几条")
}

func cmdRandom(st *store.Store, args []string) {
	fs := flag.NewFlagSet("random", flag.ExitOnError)
	lang := fs.String("lang", "", "按语言筛选，如 go/bash")
	tag := fs.String("tag", "", "按标签筛选")
	_ = fs.Parse(args)
	s, ok := st.Random(*lang, *tag)
	if !ok {
		ui.Warn("没有可抽取的片段，先用 save 添加一些吧")
		return
	}
	ui.Show(s)
}

// cmdRecent 按保存时间倒序列出最近 N 条片段（默认 10）。
func cmdRecent(st *store.Store, args []string) {
	fs := flag.NewFlagSet("recent", flag.ExitOnError)
	n := fs.Int("n", 10, "显示最近 N 条")
	_ = fs.Parse(args)
	if *n <= 0 {
		*n = 10
	}
	all := st.List()
	sort.Slice(all, func(i, j int) bool { return all[i].Created.After(all[j].Created) })
	if len(all) > *n {
		all = all[:*n]
	}
	if len(all) == 0 {
		ui.Info("还没有任何片段，用 save 添加一条吧")
		return
	}
	ui.Table(all)
}

func cmdPurge(st *store.Store) {
	ui.Header()
	n := st.PurgeDuplicates()
	if n == 0 {
		ui.Info("没有重复片段，收藏很干净")
		return
	}
	ui.Success(fmt.Sprintf("已清掉 %d 条重复片段（每组留了第一条）", n))
}

func cmdImport(st *store.Store, args []string) {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	file := fs.String("f", "snippets.json", "待导入的 JSON 文件路径（与 export 格式一致）")
	_ = fs.Parse(args)
	imported, skipped, err := st.ImportJSON(*file)
	if err != nil {
		ui.Error("导入失败: " + err.Error())
		return
	}
	ui.Success(fmt.Sprintf("导入完成：成功 %d 条，跳过 %d 条（来源 %s）", imported, skipped, *file))
}

func cmdExport(st *store.Store, args []string) {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	out := fs.String("o", "snippets.json", "输出文件路径")
	_ = fs.Parse(args)
	if err := st.ExportJSON(*out); err != nil {
		ui.Error("导出失败: " + err.Error())
		return
	}
	ui.Success("已导出到 " + *out)
}

func cmdReset(st *store.Store, args []string) {
	fs := flag.NewFlagSet("reset", flag.ExitOnError)
	yes := fs.Bool("yes", false, "确认清空，不加此参数不会执行")
	_ = fs.Parse(args)
	if !*yes {
		ui.Warn("此操作将删除全部片段，确认请加 --yes 参数")
		return
	}
	if err := st.Reset(); err != nil {
		ui.Error("清空失败: " + err.Error())
		return
	}
	ui.Success("已清空全部片段")
}

// isTerminal 粗略判断标准输入是否为终端（非管道）。
func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return true
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
