package main

import (
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// --- UI 构建 ---
func CreateUI(state *CalcState) fyne.CanvasObject {
	// --- 顶部 Tab 居中布局 ---
	// calcView/convertView/viewStack 稍后在本函数内赋值；下方闭包捕获的是变量本身，
	// 用户点击时它们早已初始化，因此可安全引用。
	var calcView, convertView fyne.CanvasObject
	var viewStack *fyne.Container

	calcLabel := widget.NewButton("计算", nil)
	convertLabel := widget.NewButton("换算", nil)

	// updateTabStyles 高亮当前激活的 Tab
	updateTabStyles := func(calcActive bool) {
		if calcActive {
			calcLabel.Importance = widget.HighImportance
			convertLabel.Importance = widget.LowImportance
		} else {
			calcLabel.Importance = widget.LowImportance
			convertLabel.Importance = widget.HighImportance
		}
		calcLabel.Refresh()
		convertLabel.Refresh()
	}

	calcLabel.OnTapped = func() {
		viewStack.Objects = []fyne.CanvasObject{calcView}
		viewStack.Refresh()
		updateTabStyles(true)
	}
	convertLabel.OnTapped = func() {
		viewStack.Objects = []fyne.CanvasObject{convertView}
		viewStack.Refresh()
		updateTabStyles(false)
	}

	// --- 定义全屏历史查看函数 ---
	showFullHistory := func() {
		historyWin := fyne.CurrentApp().NewWindow("全部历史记录")
		historyWin.Resize(fyne.NewSize(360, 640))

		// 将 Builder 内容转为切片，过滤掉可能的空行
		rawLines := strings.Split(state.snapshotHistory(), "\n")
		var data []string
		for _, line := range rawLines {
			trimmed := strings.TrimSpace(line) // 去除行首尾空白
			if trimmed == "" {
				continue
			}
			data = append(data, trimmed)
		}

		// 创建 List 组件
		list := widget.NewList(
			// 返回数据总量
			func() int {
				return len(data)
			},
			// 创建单元格外观（模板）
			func() fyne.CanvasObject {
				label := widget.NewLabel("")
				label.Alignment = fyne.TextAlignTrailing
				// 使用固定字号：旧实现在此调用 setLabelFontSize(18)，
				// 这是全局副作用，会覆盖结果标签共用的 LabelFont 字号
				label.SizeName = HistoryFont

				return container.NewPadded(label)
			},
			// 绑定数据到单元格（滚动时会被频繁调用）
			func(id widget.ListItemID, item fyne.CanvasObject) {
				text := data[id]
				label := item.(*fyne.Container).Objects[0].(*widget.Label)

				// 如果是日期标题，可以做特殊样式处理
				if strings.HasPrefix(text, "---") {
					label.Alignment = fyne.TextAlignCenter
					label.TextStyle = fyne.TextStyle{Bold: true}
				} else {
					label.Alignment = fyne.TextAlignTrailing
					label.TextStyle = fyne.TextStyle{}
				}

				label.SetText(text)
			},
		)

		// 清除逻辑
		clearBtn := widget.NewButtonWithIcon("清除全部", theme.DeleteIcon(), func() {
			dialog.ShowConfirm("确认", "确定删除吗？", func(ok bool) {
				if ok {
					state.ClearAllHistoryLocal()
					data = []string{} // 清空本地索引
					list.Refresh()    // 刷新列表
				}
			}, historyWin)
		})

		// 布局
		historyWin.SetContent(container.NewBorder(nil, clearBtn, nil, nil, list))
		historyWin.Show()

		// 自动滚动到底部（在列表渲染完成后执行）
		if len(data) > 0 {
			list.ScrollToBottom()
		}
	}

	// 定义历史显示, 使用 RichText 获得更好的排版支持
	richHistory := newAllHistoryClickable()
	richHistory.Wrapping = fyne.TextWrapBreak

	// 修改默认主题，去除上下边框阴影
	colorNameShadow := color.Transparent // color.Transparent
	customTheme := &myTheme{Theme: theme.DefaultTheme(), colorNameShadow: colorNameShadow}
	container.NewThemeOverride(richHistory, customTheme)

	// 定义输入框
	richInput := widget.NewRichText()
	// 设置对齐方式（通过段落样式）
	richInput.ExtendBaseWidget(richInput)
	richInput.Wrapping = fyne.TextWrapWord // 改为按单词换行

	// 定义结果显示
	lblResult := widget.NewLabelWithData(state.result)
	lblResult.Alignment = fyne.TextAlignTrailing

	// 即时历史显示框, 冒泡显示
	historyContainer := container.NewBorder(
		nil,                // Top
		richHistory,        // Bottom (强制文字靠底)
		nil,                // Left
		nil,                // Right
		layout.NewSpacer(), // Center (占据剩余所有空间)
	)

	// 将历史记录放在一个固定高度的滚动容器里
	scrollSession := container.NewVScroll(historyContainer)

	// notifySuppressed：重写 display 时暂停监听回环。Fyne UI 回调均在主线程执行，无需加锁
	var notifySuppressed bool

	refreshRichInput := func() {
		isBold, _ := state.isResultMode.Get()
		lblResult.TextStyle = fyne.TextStyle{Bold: isBold}

		text, _ := state.display.Get()

		// 根据当前输入框宽度和文本内容动态调整字体大小
		setActualW(richInput.Size().Width - theme.Padding()*4) // 留出一些内边距空间
		changeText, isFinal := updateFontSizeBasedOnWidth(text)

		// 结果模式下按内容自适应结果标签字号；输入模式固定 18
		if isBold {
			textResult, _ := state.result.Get()
			for _, size := range adaptiveFontSizes {
				if measureWidth(textResult, size) <= getActualW() {
					setLabelFontSize(size)
					break
				}
			}
			setRichInputFontSize(18)
		} else {
			setLabelFontSize(18)
		}
		lblResult.SizeName = LabelFont

		if isFinal {
			notifySuppressed = true
			state.display.Set(changeText)
			notifySuppressed = false
		}

		// 更新 RichText 内容
		richInput.Segments = []widget.RichTextSegment{
			&widget.TextSegment{
				Text: changeText,
				Style: widget.RichTextStyle{
					TextStyle: fyne.TextStyle{Bold: !isBold}, // 非结果模式时加粗
					// 使用 Fyne 定义的 SizeName
					SizeName: RichInputFont,
					// 设置向右对齐
					Alignment: fyne.TextAlignTrailing,
				},
			},
		}

		richInput.Refresh()
		lblResult.Refresh()
	}

	// --- 创建不同的按键布局 ---
	calcGrid := createCalculatorGrid(state)   // 开始时的计算器 4x5 布局
	calcBigGrid := createConverterGrid(state) // 新的布局 5x7 布局

	// --- 定义动态按键容器 (Stack) --- Stack 容器会自动填满可用空间，并显示最上层的对象
	keypadContainer := container.NewStack(calcGrid)

	// 监听器同步注册：旧实现放在后台 goroutine 中，启动初期（goroutine 尚未调度时）
	// 的按键可能发生在注册完成之前，导致事件丢失或布局切换失效。
	// Fyne 的 binding 监听器本身线程安全，无需也不应延迟到后台注册。

	// 每次更新历史时，自动滚动到底部
	state.history.AddListener(binding.NewDataListener(func() {
		hText, _ := state.history.Get()

		richHistory.Segments = []widget.RichTextSegment{
			&widget.TextSegment{
				Text: hText,
				Style: widget.RichTextStyle{
					// 设置为禁用色（灰色）
					ColorName: theme.ColorNameDisabled,
					SizeName:  SmallFont,
					Alignment: fyne.TextAlignTrailing,
				},
			},
		}

		richHistory.Refresh()
		time.AfterFunc(time.Millisecond*50, func() {
			fyne.Do(func() { scrollSession.ScrollToBottom() })
		})
	}))

	state.display.AddListener(binding.NewDataListener(func() {
		if !notifySuppressed {
			refreshRichInput()
		}
	}))

	// --- 监听模式变化 (OnEqual 动作会触发这里) ---
	state.isResultMode.AddListener(binding.NewDataListener(func() {
		refreshRichInput() // 按下等号时也要刷新一次颜色和粗细
	}))

	state.isCalcBig.AddListener(binding.NewDataListener(func() {
		if ok, _ := state.isCalcBig.Get(); ok {
			keypadContainer.Objects = []fyne.CanvasObject{calcBigGrid}
			keypadContainer.Refresh()
		} else {
			keypadContainer.Objects = []fyne.CanvasObject{calcGrid}
			keypadContainer.Refresh()
		}
	}))

	// 设置显示全部历史
	historyIcon := widget.NewButtonWithIcon("", theme.HistoryIcon(), showFullHistory)
	historyIcon.Importance = widget.LowImportance

	// 版本号标签：左上角小号灰字（如 "v1.1.5"）。
	// 取值来自主包的 appVersion，构建时可用 -ldflags 注入
	versionLabel := widget.NewRichText()
	versionLabel.Segments = []widget.RichTextSegment{
		&widget.TextSegment{
			Text: "v" + appVersion,
			Style: widget.RichTextStyle{
				ColorName: theme.ColorNameDisabled,
				SizeName:  SmallFont,
			},
		},
	}

	// 下方输入区容器
	inputArea := container.NewVBox(
		richInput,
		lblResult,
	)

	// 最终的 topBar：左边是版本号，两侧是 Spacer，中间是 Tabs，最右边是历史按钮
	topBar := container.NewBorder(nil, nil, container.NewPadded(versionLabel), historyIcon,
		container.NewHBox(layout.NewSpacer(), calcLabel, convertLabel, layout.NewSpacer()),
	)

	// 计算器视图：输入/历史区 + 键盘（topBar 移到外层，跨 Tab 持久）
	calcDisplay := container.NewBorder(
		nil,           // Top（topBar 移到外层 Border）
		inputArea,     // Bottom
		nil,           // Left
		nil,           // Right
		scrollSession, // Center (自动填充)
	)
	calcView = container.New(&ratioLayout{ratio: 0.47}, calcDisplay, keypadContainer)

	// 换算视图：通用单位换算
	convertView = createConverterView()

	// 可切换内容容器：初始显示计算器
	viewStack = container.NewStack(calcView)

	// 初始 Tab 样式：计算器激活
	updateTabStyles(true)

	// 创建一个透明的矩形作为底部的“垫片”，高度设置为 20
	bottomSpacer := canvas.NewRectangle(color.Transparent)
	bottomSpacer.SetMinSize(fyne.NewSize(0, 7))

	// 最终布局：topBar 持久在顶部，中间 Tab 内容可切换，底部垫片
	return container.NewBorder(topBar, bottomSpacer, nil, nil, viewStack)
}

// btnStyle 按钮样式枚举：替代旧的魔法数字 int（0/1/2/3），提高可读性与类型安全
type btnStyle int

const (
	btnNormal  btnStyle = iota // 普通数字键
	btnAccent                  // 强调键：运算符/功能键
	btnWarning                 // 警告键：C/=
	btnConfirm                 // 确认键（与强调同级）
)

// style: 按钮样式（见 btnStyle 枚举）
// 根据文本内容自动设置字体颜色和背景颜色，并创建按钮
func makeBtn(text string, icon fyne.Resource, style btnStyle, action func()) fyne.CanvasObject {
	var b *widget.Button
	if icon != nil {
		// 如果有图标，创建图标按钮（可以带文字，也可以 text 传 ""）
		b = widget.NewButtonWithIcon(text, icon, action)
	} else {
		// 否则创建普通文字按钮
		b = widget.NewButton(text, action)
	}

	colorFont := color.Gray16{Y: 0}
	colorBackground := color.NRGBA{R: 242, G: 242, B: 242, A: 255}
	// 单个字符且为数字时使用深灰前景（旧的字符串区间比较依赖 "1/x"/"2nd" 显式排除，较脆弱）
	if len(text) == 1 && text[0] >= '0' && text[0] <= '9' {
		colorFont = color.Gray16{Y: 32768}
	}
	if text == "+" || text == "-" || text == "×" || text == "÷" || text == "xʸ" || text == "x!" ||
		text == "(" || text == "1/x" || text == ")" || text == "π" || text == "2nd" || text == "e" {
		colorBackground = color.NRGBA{R: 220, G: 235, B: 255, A: 255} // 淡蓝色背景
	}
	customTheme := &myTheme{Theme: theme.DefaultTheme(), textSize: 30, colorFont: colorFont, colorBackground: colorBackground}

	container.NewThemeOverride(b, customTheme)

	switch style {
	case btnWarning:
		b.Importance = widget.WarningImportance
	case btnNormal, btnAccent, btnConfirm:
		b.Importance = widget.HighImportance
	default:
		b.Importance = widget.MediumImportance
	}
	return container.NewStack(b)
}

// 创建一个新的按键布局，包含更多科学计算功能
func createConverterGrid(state *CalcState) fyne.CanvasObject {
	var degBtn *widget.Button

	colorBackground := color.NRGBA{R: 220, G: 235, B: 255, A: 255} // 淡蓝色背景
	customTheme := &myTheme{Theme: theme.DefaultTheme(), textSize: 30, colorBackground: colorBackground}

	// 使用一个特殊的构造逻辑或直接创建，以便拿到指针
	// 我们直接写一个闭包来生成这个特定按钮
	degBtn = widget.NewButton("DEG", state.OnDegToRad)
	degBtn.Importance = widget.HighImportance
	container.NewThemeOverride(degBtn, customTheme)
	// 将其包装进你想要的容器格式
	degBtnObj := container.NewStack(degBtn)

	// 为 IsRadian 增加监听器，实现 UI 自动同步
	state.isRadian.AddListener(binding.NewDataListener(func() {
		isRad, _ := state.isRadian.Get()
		if isRad {
			degBtn.SetText("RAD")
		} else {
			degBtn.SetText("DEG")
		}
	}))

	// 定义一个用于存储需要切换文本的按钮的 Map
	toggleButtons := make(map[string]*widget.Button)

	// 修改后的快捷创建函数，会将按钮存入 map
	makeToggleBtn := func(id string, style btnStyle) fyne.CanvasObject {
		btn := widget.NewButton(id, func() { state.OnAdvancedTap(id) })
		toggleButtons[id] = btn // 存入引用

		colorBackground := color.NRGBA{R: 220, G: 235, B: 255, A: 255} // 淡蓝色背景
		customTheme := &myTheme{Theme: theme.DefaultTheme(), textSize: 30, colorBackground: colorBackground}
		container.NewThemeOverride(btn, customTheme)
		// 设置样式（同makeBtn 逻辑）
		if style == btnAccent {
			btn.Importance = widget.HighImportance
		}
		return container.NewStack(btn)
	}

	//定义 2nd 模式切换逻辑
	state.is2ndMode.AddListener(binding.NewDataListener(func() {
		is2nd, _ := state.is2ndMode.Get()

		// 定义对应的文字映射
		labels := map[string][2]string{
			"sin": {"sin", "asin"},
			"cos": {"cos", "acos"},
			"tan": {"tan", "atan"},
			"lg":  {"lg", "10ˣ"},
			"ln":  {"ln", "eˣ"},
			"√x":  {"√x", "x²"},
		}

		for id, btn := range toggleButtons {
			if pair, ok := labels[id]; ok {
				if is2nd {
					btn.SetText(pair[1])
				} else {
					btn.SetText(pair[0])
				}
			}
		}
	}))

	grid := container.NewGridWithColumns(5,
		makeBtn("2nd", nil, btnAccent, state.OnToggle2nd),
		degBtnObj,
		makeToggleBtn("sin", btnAccent), // 改为调用高级功能
		makeToggleBtn("cos", btnAccent),
		makeToggleBtn("tan", btnAccent),

		makeBtn("xʸ", nil, btnAccent, func() { state.OnTap("^") }), // 幂运算通常需要输入两个数
		makeToggleBtn("lg", btnAccent),
		makeToggleBtn("ln", btnAccent),
		makeBtn("(", nil, btnAccent, func() { state.OnTap("(") }),
		makeBtn(")", nil, btnAccent, func() { state.OnTap(")") }),

		makeToggleBtn("√x", btnAccent),
		makeBtn("C", nil, btnWarning, state.OnClear),
		makeBtn("⌫", nil, btnNormal, state.OnBackspace),
		makeBtn("%", nil, btnNormal, func() { state.OnTap("%") }),
		makeBtn("÷", nil, btnAccent, func() { state.OnTap("÷") }),

		makeBtn("x!", nil, btnAccent, func() { state.OnAdvancedTap("x!") }),
		makeBtn("7", nil, btnNormal, func() { state.OnTap("7") }),
		makeBtn("8", nil, btnNormal, func() { state.OnTap("8") }),
		makeBtn("9", nil, btnNormal, func() { state.OnTap("9") }),
		makeBtn("×", nil, btnAccent, func() { state.OnTap("×") }),

		makeBtn("1/x", nil, btnAccent, func() { state.OnAdvancedTap("1/x") }),
		makeBtn("4", nil, btnNormal, func() { state.OnTap("4") }),
		makeBtn("5", nil, btnNormal, func() { state.OnTap("5") }),
		makeBtn("6", nil, btnNormal, func() { state.OnTap("6") }),
		makeBtn("-", nil, btnAccent, func() { state.OnTap("-") }),

		makeBtn("π", nil, btnAccent, func() { state.OnAdvancedTap("π") }),
		makeBtn("1", nil, btnNormal, func() { state.OnTap("1") }),
		makeBtn("2", nil, btnNormal, func() { state.OnTap("2") }),
		makeBtn("3", nil, btnNormal, func() { state.OnTap("3") }),
		makeBtn("+", nil, btnAccent, func() { state.OnTap("+") }),

		makeBtn("", theme.GridIcon(), btnNormal, state.OnGoBigGrid),
		makeBtn("e", nil, btnAccent, func() { state.OnAdvancedTap("e") }),
		makeBtn("0", nil, btnNormal, func() { state.OnTap("0") }),
		makeBtn(".", nil, btnNormal, func() { state.OnTap(".") }),
		makeBtn("=", nil, btnWarning, state.OnEqual),
	)

	return grid
}

// 创建一个新的按键布局，包含基本的计算功能（4x5 布局）
func createCalculatorGrid(state *CalcState) fyne.CanvasObject {
	grid := container.NewGridWithColumns(4,
		makeBtn("C", nil, btnWarning, state.OnClear),
		makeBtn("⌫", nil, btnNormal, state.OnBackspace),
		makeBtn("%", nil, btnNormal, func() { state.OnTap("%") }),
		makeBtn("÷", nil, btnConfirm, func() { state.OnTap("÷") }),

		makeBtn("7", nil, btnNormal, func() { state.OnTap("7") }),
		makeBtn("8", nil, btnNormal, func() { state.OnTap("8") }),
		makeBtn("9", nil, btnNormal, func() { state.OnTap("9") }),
		makeBtn("×", nil, btnConfirm, func() { state.OnTap("×") }),

		makeBtn("4", nil, btnNormal, func() { state.OnTap("4") }),
		makeBtn("5", nil, btnNormal, func() { state.OnTap("5") }),
		makeBtn("6", nil, btnNormal, func() { state.OnTap("6") }),
		makeBtn("-", nil, btnConfirm, func() { state.OnTap("-") }),

		makeBtn("1", nil, btnNormal, func() { state.OnTap("1") }),
		makeBtn("2", nil, btnNormal, func() { state.OnTap("2") }),
		makeBtn("3", nil, btnNormal, func() { state.OnTap("3") }),
		makeBtn("+", nil, btnConfirm, func() { state.OnTap("+") }),

		makeBtn("", theme.GridIcon(), btnNormal, state.OnGoBigGrid),
		makeBtn("0", nil, btnNormal, func() { state.OnTap("0") }),
		makeBtn(".", nil, btnNormal, func() { state.OnTap(".") }),
		makeBtn("=", nil, btnWarning, state.OnEqual),
	)

	return grid
}

// 定义一个新的 RichText 组件，重写 Tapped 方法实现点击切换颜色的功能
type allHistoryClickable struct {
	widget.RichText
}

// 处理点击事件
func (t *allHistoryClickable) Tapped(_ *fyne.PointEvent) {
	if len(t.Segments) == 0 {
		return
	}

	// 先根据第一个片段判断当前状态（是灰还是亮）；安全断言防止片段类型不符时 panic
	firstSeg, ok := t.Segments[0].(*widget.TextSegment)
	if !ok {
		return
	}
	targetColor := theme.ColorNameForeground
	if firstSeg.Style.ColorName == theme.ColorNameForeground {
		targetColor = theme.ColorNameDisabled
	}

	// 遍历所有片段，统一修改颜色
	for _, seg := range t.Segments {
		if txtSeg, ok := seg.(*widget.TextSegment); ok {
			txtSeg.Style.ColorName = targetColor
		}
	}

	// 刷新 UI
	t.Refresh()
}

// 创建一个新的 allHistoryClickable 实例，并进行必要的初始化
func newAllHistoryClickable() *allHistoryClickable {
	t := &allHistoryClickable{}

	t.ExtendBaseWidget(t) // 必须在这里扩展
	// 关键：触发内部初始化，确保 MinSize 计算正常
	t.Segments = []widget.RichTextSegment{}
	t.Scroll = container.ScrollNone
	return t
}

// 定义一个自定义布局，按照给定的比例分配上下两个区域的空间
type ratioLayout struct {
	ratio float32 // 上部占比，如 0.4
}

// 实现 Layout 方法，根据给定的 size 和 ratio 分配空间
func (r *ratioLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	topHeight := size.Height * r.ratio
	objects[0].Resize(fyne.NewSize(size.Width, topHeight))
	objects[0].Move(fyne.NewPos(0, 0))

	objects[1].Resize(fyne.NewSize(size.Width, size.Height-topHeight))
	objects[1].Move(fyne.NewPos(0, topHeight))
}

// 实现 MinSize 方法，返回一个合理的最小尺寸，避免过小导致布局混乱
func (r *ratioLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(100, 100) // 设置一个基础最小尺寸
}
