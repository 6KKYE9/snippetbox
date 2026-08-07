package ui

import "testing"

// TestCharWidth 验证各类字符的显示宽度判定。
func TestCharWidth(t *testing.T) {
	cases := []struct {
		r    rune
		want int
	}{
		{'a', 1},
		{'中', 2},
		{'★', 1}, // 杂项符号区，多数终端按 1 宽
		{'ｱ', 1}, // 半角片假名 U+FF61，必须 1 宽
		{'ア', 2}, // 全宽片假名
		{'？', 2}, // 全角问号 U+FF1F
	}
	for _, c := range cases {
		if got := charWidth(c.r); got != c.want {
			t.Fatalf("charWidth(%q)=%d 期望 %d", c.r, got, c.want)
		}
	}
}

func TestDispWidthMixed(t *testing.T) {
	// "a中ｱ" 应为 1+2+1=4
	if got := dispWidth("a中ｱ"); got != 4 {
		t.Fatalf("dispWidth(a中ｱ)=%d 期望 4", got)
	}
}
