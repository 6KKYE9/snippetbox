package ui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"snippetbox/internal/store"
)

// 颜色转义码
const (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Red    = "\033[31m"
	Green  = "\033[32m"
	Yellow = "\033[33m"
	Cyan   = "\033[36m"
	Gray   = "\033[90m"
)

// Header 打印程序标题。
func Header() {
	fmt.Println(Bold + Cyan + "  SnippetBox" + Reset + Gray + "  · 本地代码片段与命令速查" + Reset)
	fmt.Println(Gray + "  ------------------------------" + Reset)
}

// Info 输出普通信息。
func Info(msg string) {
	fmt.Println(Gray + "  " + msg + Reset)
}

// Success 输出成功信息。
func Success(msg string) {
	fmt.Println(Green + "  ✓ " + msg + Reset)
}

// Warn 输出警告信息。
func Warn(msg string) {
	fmt.Println(Yellow + "  ! " + msg + Reset)
}

// Error 输出错误信息。
func Error(msg string) {
	fmt.Println(Red + "  ✗ " + msg + Reset)
}

// Table 打印片段列表表格。
func Table(items []store.Snippet) {
	if len(items) == 0 {
		Info("暂无片段，用 save 添加一条吧")
		return
	}
	cols := []string{"标题", "语言", "标签", "备注", "ID"}
	widths := colWidths(items, cols)
	divider(widths)
	cells(widths, cols)
	divider(widths)
	for _, s := range items {
		tags := strings.Join(s.Tags, "、")
		cells(widths, []string{s.Title, s.Lang, tags, s.Note, s.ID})
	}
	divider(widths)
	fmt.Printf(Gray+"  共 %d 条\n"+Reset, len(items))
}

func colWidths(items []store.Snippet, cols []string) []int {
	w := make([]int, len(cols))
	for i, c := range cols {
		w[i] = dispWidth(c)
	}
	for _, s := range items {
		check := []string{s.Title, s.Lang, strings.Join(s.Tags, "、"), s.Note, s.ID}
		for i, v := range check {
			if d := dispWidth(v); d > w[i] {
				w[i] = d
			}
		}
	}
	return w
}

func divider(w []int) {
	var sb strings.Builder
	sb.WriteString(Gray + "  +")
	for _, c := range w {
		sb.WriteString(strings.Repeat("-", c+2))
		sb.WriteString("+")
	}
	sb.WriteString(Reset)
	fmt.Println(sb.String())
}

func cells(w []int, vals []string) {
	var sb strings.Builder
	sb.WriteString(Gray + "  |" + Reset)
	for i, v := range vals {
		pad := w[i] - dispWidth(v)
		if pad < 0 {
			pad = 0
		}
		sb.WriteString(" " + v + strings.Repeat(" ", pad) + " " + Gray + "|" + Reset)
	}
	fmt.Println(sb.String())
}

// Show 打印单条片段详情（含内容）。
func Show(s store.Snippet) {
	Header()
	fmt.Printf("  %s%s\n", Bold+"标题: "+Reset, s.Title)
	fmt.Printf("  %s%s\n", Bold+"语言: "+Reset, s.Lang)
	fmt.Printf("  %s%s\n", Bold+"标签: "+Reset, strings.Join(s.Tags, "、"))
	fmt.Printf("  %s%s\n", Bold+"备注: "+Reset, s.Note)
	fmt.Printf("  %s%s\n", Bold+"ID:   "+Reset, s.ID)
	fmt.Println(Gray + "  ----- 内容 -----" + Reset)
	for _, line := range strings.Split(s.Content, "\n") {
		fmt.Println("  " + line)
	}
}

// Copy 将文本复制到系统剪贴板，返回是否成功。
func Copy(text string) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// clip.exe 从标准输入读取，兼容性优于 Set-Clipboard（后者在无窗口会话受限）
		cmd = exec.Command("clip")
		cmd.Stdin = strings.NewReader(text)
	case "darwin":
		cmd = exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
	default:
		cmd = exec.Command("xclip", "-selection", "clipboard")
		cmd.Stdin = strings.NewReader(text)
	}
	if err := cmd.Run(); err != nil {
		return false
	}
	return true
}

func dispWidth(s string) int {
	n := 0
	for _, r := range s {
		if r > 0x2E7F {
			n += 2
		} else {
			n++
		}
	}
	return n
}
