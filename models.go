package main

import (
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/storage"
)

// 历史记录容量限制：超过上限时仅保留最后若干行，防止显示与落盘无限增长
const (
	historyMaxBytes  = 500 * 1024
	historyKeepLines = 5000
)

var (
	isChangeRow       bool             // 是否需要换行（经 setIsChangeRow/getIsChangeRow 访问，受 stateMutex 保护）
	stateMutex        sync.Mutex       // 统一保护以下 UI 度量全局状态
	richInputFontSize float32    = 42  // 初始字体大小，后续会根据输入动态调整
	labelFontSize     float32    = 18  // 历史记录标签的字体大小
	actualW           float32    = 300 // 当前输入框可用宽度，UI 初始化时动态赋值
)

// --- 全局 UI 度量的访问器：读写统一加锁，消除裸读裸写与半套锁 ---

func setIsChangeRow(v bool) {
	stateMutex.Lock()
	isChangeRow = v
	stateMutex.Unlock()
}

func getIsChangeRow() bool {
	stateMutex.Lock()
	defer stateMutex.Unlock()
	return isChangeRow
}

func setRichInputFontSize(v float32) {
	stateMutex.Lock()
	richInputFontSize = v
	stateMutex.Unlock()
}

func getRichInputFontSize() float32 {
	stateMutex.Lock()
	defer stateMutex.Unlock()
	return richInputFontSize
}

func setLabelFontSize(v float32) {
	stateMutex.Lock()
	labelFontSize = v
	stateMutex.Unlock()
}

func getLabelFontSize() float32 {
	stateMutex.Lock()
	defer stateMutex.Unlock()
	return labelFontSize
}

func setActualW(v float32) {
	stateMutex.Lock()
	actualW = v
	stateMutex.Unlock()
}

func getActualW() float32 {
	stateMutex.Lock()
	defer stateMutex.Unlock()
	return actualW
}

// capHistoryText 按行数与字节双上限裁剪历史文本：
// 先保留最后 historyKeepLines 行；若仍超出 historyMaxBytes（例如单行超长），
// 继续从头部丢弃整行，确保内存与落盘占用都有硬上限。
// 旧实现只按行数裁剪，行数少但字节多时会突破上限。
func capHistoryText(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) > historyKeepLines {
		lines = lines[len(lines)-historyKeepLines:]
	}
	// 增量统计总字节（含换行符），避免循环内反复 Join 造成 O(n²)
	total := len(lines) - 1 // 换行符数量
	for _, l := range lines {
		total += len(l)
	}
	start := 0
	for total > historyMaxBytes && len(lines)-start > 1 {
		// 从头部丢弃一行：去掉该行内容及其相邻的一个换行符
		total -= len(lines[start]) + 1
		start++
	}
	return strings.Join(lines[start:], "\n")
}

// adaptiveFontSizes 字号自适应表（step=2），模型与 UI 共用，避免重复定义
var adaptiveFontSizes = [...]float32{42, 40, 38, 36, 34, 32, 30, 28, 26, 24, 22, 20, 18}

// 字体大小自适应：先按字号递减缩小，缩到最小仍超宽时按运算符换行
func updateFontSizeBasedOnWidth(text string) (string, bool) {
	changeText := text
	w := getActualW()
	if w <= 0 {
		return changeText, false
	}

	if getIsChangeRow() {
		lastNewlineIdx := strings.LastIndex(changeText, "\n")
		searchStart := 0
		if lastNewlineIdx != -1 {
			searchStart = lastNewlineIdx + 1
		}
		lastLine := changeText[searchStart:]
		if measureWidth(lastLine, 18) > w {
			operators := "+-×÷*/="

			// 从行尾向左找最后一个可换行的运算符位置（LastIndexAny 返回 rune 边界）
			searchPos := len(lastLine)
			foundIdx := -1
			for {
				idx := strings.LastIndexAny(lastLine[:searchPos], operators)
				if idx == -1 {
					break // 没有运算符可用
				}
				if measureWidth(lastLine[:idx], 18) <= w {
					foundIdx = idx
					break
				}
				searchPos = idx
			}

			if foundIdx != -1 {
				absoluteOpIdx := searchStart + foundIdx
				changeText = changeText[:absoluteOpIdx] + "\n" + changeText[absoluteOpIdx:]
				return changeText, true
			}

			// 保底：整行无可用符号时在最后一个字符前强制换行。
			// 按 rune 边界计算插入点，避免多字节字符（如 × ÷ π）被撕裂成非法 UTF-8
			if runes := []rune(lastLine); len(runes) > 0 {
				lastRuneBytes := utf8.RuneLen(runes[len(runes)-1])
				absoluteOpIdx := searchStart + len(lastLine) - lastRuneBytes
				changeText = changeText[:absoluteOpIdx] + "\n" + changeText[absoluteOpIdx:]
				return changeText, true
			}
			return text, false
		}
		return text, false
	}

	// 二分查找：adaptiveFontSizes 降序，找满足宽度的最大字号。
	// RenderedTextSize 涉及文本整形，开销较大；二分把测量次数从最多 13 次降到约 4 次
	lo, hi := 0, len(adaptiveFontSizes)-1
	best := -1
	for lo <= hi {
		mid := (lo + hi) / 2
		if measureWidth(text, adaptiveFontSizes[mid]) <= w {
			best = mid
			hi = mid - 1 // 继续尝试更大的字号
		} else {
			lo = mid + 1
		}
	}
	if best >= 0 {
		setRichInputFontSize(adaptiveFontSizes[best])
		return text, false
	}
	setRichInputFontSize(18) // 降到最低
	setIsChangeRow(true)
	// 递归进入换行分支执行符号换行
	return updateFontSizeBasedOnWidth(text)
}

// 测量文本在特定字号下的物理宽度
func measureWidth(text string, fontSize float32) float32 {
	style := fyne.TextStyle{Bold: true}
	if fyne.CurrentApp() == nil || fyne.CurrentApp().Driver() == nil {
		// 无驱动环境（单测）下的近似值，仅供测试参考；按 rune 计数避免多字节字符高估
		return float32(utf8.RuneCountInString(text)) * fontSize
	}
	size, _ := fyne.CurrentApp().Driver().RenderedTextSize(text, fontSize, style, nil)
	return size.Width
}

type CalcState struct {
	win fyne.Window

	display           binding.String   // 当前输入的算式
	result            binding.String   // 当前算式的结果预览
	history           binding.String   // 历史记录（每次计算完成后追加）
	allHistoryBuilder *strings.Builder // 用于保存所有历史记录的字符串，方便写入文件
	saveFileName      string           // 本地文件名（如 "history.txt"）
	lastRecordDate    string           // 记录上一次写入时的日期（如 "2026-03-31"）

	historyMu sync.Mutex // 保护 allHistoryBuilder 与 lastRecordDate（生命周期回调可能与主线程并发）

	isNewNumber bool // 是否正在输入一个新的数字（而不是继续在当前数字后面输入）

	isResultMode binding.Bool // true 代表显示结果（结果粗），false 代表输入中（输入粗)
	isCalcBig    binding.Bool // 是否使用高级计算布局
	isRadian     binding.Bool // true 为弧度模式，false 为角度模式
	is2ndMode    binding.Bool // 是否处于 2nd 模式

	isInterceptingForScore bool            // 是否正在拦截输入
	onScoreInput           func(string)    // 拦截时的回调函数
	scoreOverlay           *fyne.Container // 平摊功能的 UI 容器
}

// 构造函数，初始化状态
func NewCalcState(w fyne.Window) *CalcState {
	s := &CalcState{
		display:           binding.NewString(),
		result:            binding.NewString(),
		history:           binding.NewString(),
		allHistoryBuilder: &strings.Builder{},
		saveFileName:      "history.txt",
		isNewNumber:       true,
		isResultMode:      binding.NewBool(),
		isCalcBig:         binding.NewBool(),
		isRadian:          binding.NewBool(),
		is2ndMode:         binding.NewBool(),
		win:               w,
	}
	s.display.Set("")
	s.result.Set("0")
	s.isResultMode.Set(true) // 初始结果行粗
	s.isCalcBig.Set(false)
	s.isRadian.Set(false) // 默认角度模式
	s.is2ndMode.Set(false)
	return s
}

// snapshotHistory 在锁内取出一份历史快照，供 UI 读取，避免与生命周期回调的写入竞争
func (s *CalcState) snapshotHistory() string {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	return s.allHistoryBuilder.String()
}

// appendHistoryLine 追加一行到界面历史绑定；超过容量上限时裁剪旧行（与落盘策略一致）
func (s *CalcState) appendHistoryLine(line string) {
	h, _ := s.history.Get()
	updated := line
	if h != "" {
		updated = h + "\n" + line // 旧实现无条件前置 "\n"，首条记录会带一个空行
	}
	if len(updated) > historyMaxBytes {
		updated = capHistoryText(updated)
	}
	s.history.Set(updated)
}

// 清除所有历史记录（包括内存和本地文件）
func (s *CalcState) ClearAllHistoryLocal() error {
	s.history.Set("")
	s.historyMu.Lock()
	s.allHistoryBuilder.Reset()
	// 重置日期标记：否则清空后当天的新记录会因 lastRecordDate 相同而缺失日期标题
	s.lastRecordDate = ""
	s.historyMu.Unlock()

	rootURI := fyne.CurrentApp().Storage().RootURI()
	if rootURI == nil {
		return nil
	}

	fileURI, err := storage.Child(rootURI, "history.txt")
	if err != nil {
		log.Printf("清除历史：无法定位 history.txt: %v", err)
		return nil
	}

	err = storage.Delete(fileURI)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil
		}
		log.Printf("清除历史：删除文件失败: %v", err)
		return err
	}
	return nil
}

// 记录历史：每次计算完成后调用（主线程），参数是算式和结果
func (s *CalcState) recordToHistory(expression string, result string) {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()

	now := time.Now().Format("2006-01-02")

	// 只有当日期变了（或者是 APP 启动后的第一次记录），才插入标题
	if s.lastRecordDate != now {
		dateHeader := "--- " + now + " ---"
		if !strings.Contains(s.allHistoryBuilder.String(), dateHeader) {
			s.allHistoryBuilder.WriteString("\n" + dateHeader + "\n")
		}
		s.lastRecordDate = now
	}

	entry := fmt.Sprintf("%s = %s\n", expression, result)
	s.allHistoryBuilder.WriteString(entry)

	// builder 内存上限：旧实现只在落盘时裁剪，长时间前台使用会无限增长。
	// 仅在超限时重建，避免每次记录都付出裁剪开销
	if s.allHistoryBuilder.Len() > historyMaxBytes {
		content := capHistoryText(s.allHistoryBuilder.String())
		s.allHistoryBuilder.Reset()
		s.allHistoryBuilder.WriteString(content)
	}
}

// 保存历史到文件：在应用退到后台或者被系统停止时调用。
// 截断与取值在锁内完成，文件 IO 在锁外执行，避免长时间持锁阻塞主线程
func (s *CalcState) saveHistoryToFile() {
	s.historyMu.Lock()
	if s.allHistoryBuilder.Len() == 0 {
		s.historyMu.Unlock()
		return // 没有内容，避免覆写空文件
	}
	content := s.allHistoryBuilder.String()
	if len(content) > historyMaxBytes {
		content = capHistoryText(content)
		s.allHistoryBuilder.Reset()
		s.allHistoryBuilder.WriteString(content)
	}
	s.historyMu.Unlock()

	rootURI := fyne.CurrentApp().Storage().RootURI()
	if rootURI == nil {
		log.Printf("保存历史失败：无法获取存储根目录")
		return
	}

	fileURI, err := storage.Child(rootURI, s.saveFileName)
	if err != nil {
		log.Printf("保存历史失败：无法定位 %s: %v", s.saveFileName, err)
		return
	}

	writer, err := storage.Writer(fileURI)
	if err != nil {
		log.Printf("保存历史失败：无法打开写入器: %v", err)
		return
	}
	defer writer.Close()

	if _, err := writer.Write([]byte(content)); err != nil {
		log.Printf("保存历史失败：写入 %s 出错: %v", s.saveFileName, err)
	}
}

// 从文件加载历史：启动时同步调用（文件上限约 500KB，无感知耗时），返回内容字节
func (s *CalcState) loadHistoryFromFile() []byte {
	rootURI := fyne.CurrentApp().Storage().RootURI()
	if rootURI == nil {
		return nil
	}

	fileURI, err := storage.Child(rootURI, s.saveFileName)
	if err != nil {
		return nil
	}

	reader, err := storage.Reader(fileURI)
	if err != nil {
		// 文件不存在是正常的（第一次运行），直接返回空
		return nil
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		log.Printf("读取历史文件失败: %v", err)
		return nil
	}
	return data
}
