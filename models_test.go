package main

import (
	"strings"
	"testing"
)

// capHistoryText：字节超限时应从头部丢弃整行，保留末尾内容（修复旧实现仅按行数裁剪的漏洞）
func TestCapHistoryTextByteLimit(t *testing.T) {
	longLine := strings.Repeat("x", historyMaxBytes+100)
	text := "a\n" + longLine + "\nb"

	got := capHistoryText(text)
	if len(got) > historyMaxBytes {
		t.Fatalf("len(got) = %d, want <= %d", len(got), historyMaxBytes)
	}
	if !strings.HasSuffix(got, "b") {
		t.Fatalf("got should keep the tail line %q, got %q", "b", tail(got, 40))
	}
}

// capHistoryText：行数超限时保留最后 historyKeepLines 行
func TestCapHistoryTextLineLimit(t *testing.T) {
	var lines []string
	for i := 0; i < historyKeepLines+10; i++ {
		lines = append(lines, "line")
	}
	text := strings.Join(lines, "\n")

	got := capHistoryText(text)
	if n := strings.Count(got, "\n") + 1; n != historyKeepLines {
		t.Fatalf("line count = %d, want %d", n, historyKeepLines)
	}
}

// capHistoryText：未超限内容原样保留
func TestCapHistoryTextNoTrim(t *testing.T) {
	text := "1+1 = 2\n2+2 = 4"
	if got := capHistoryText(text); got != text {
		t.Fatalf("got = %q, want %q", got, text)
	}
}

// tail 返回字符串末尾 n 个字节（仅用于测试失败信息）
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
