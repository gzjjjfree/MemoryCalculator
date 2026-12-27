package main

import (
	"math"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// unitDef 定义一个单位及其相对基准单位的仿射换算关系。
// 线性单位 toBase = v*factor、fromBase = v/factor；
// 温度等带偏移的单位用仿射变换，统一同一模型即可覆盖。
type unitDef struct {
	name     string // 显示名称，如 "米"
	symbol   string // 符号，如 "m"
	toBase   func(float64) float64
	fromBase func(float64) float64
}

// label 返回单位选择器中的显示文本，如 "米 (m)"。
func (u unitDef) label() string {
	if u.symbol == "" {
		return u.name
	}
	return u.name + " (" + u.symbol + ")"
}

// linearUnit 创建相对于基准单位换算系数为 factor 的线性单位。
func linearUnit(name, symbol string, factor float64) unitDef {
	return unitDef{
		name:     name,
		symbol:   symbol,
		toBase:   func(v float64) float64 { return v * factor },
		fromBase: func(v float64) float64 { return v / factor },
	}
}

// categoryDef 一个换算类别（如长度），包含一组单位。
type categoryDef struct {
	name  string
	units []unitDef
}

// converterCategories 通用单位换算类别表（注释标注基准单位）。
var converterCategories = []categoryDef{
	{
		name: "长度", // 基准：米
		units: []unitDef{
			linearUnit("公里", "km", 1000),
			linearUnit("米", "m", 1),
			linearUnit("厘米", "cm", 0.01),
			linearUnit("毫米", "mm", 0.001),
			linearUnit("英里", "mi", 1609.344),
			linearUnit("码", "yd", 0.9144),
			linearUnit("英尺", "ft", 0.3048),
			linearUnit("英寸", "in", 0.0254),
		},
	},
	{
		name: "质量", // 基准：千克
		units: []unitDef{
			linearUnit("吨", "t", 1000),
			linearUnit("千克", "kg", 1),
			linearUnit("克", "g", 0.001),
			linearUnit("毫克", "mg", 1e-6),
			linearUnit("磅", "lb", 0.45359237),
			linearUnit("盎司", "oz", 0.028349523125),
		},
	},
	{
		name: "温度", // 基准：开尔文（仿射）
		units: []unitDef{
			{name: "开尔文", symbol: "K",
				toBase:   func(v float64) float64 { return v },
				fromBase: func(v float64) float64 { return v }},
			{name: "摄氏度", symbol: "°C",
				toBase:   func(v float64) float64 { return v + 273.15 },
				fromBase: func(v float64) float64 { return v - 273.15 }},
			{name: "华氏度", symbol: "°F",
				toBase:   func(v float64) float64 { return (v + 459.67) * 5 / 9 },
				fromBase: func(v float64) float64 { return v*9/5 - 459.67 }},
		},
	},
	{
		name: "速度", // 基准：米/秒
		units: []unitDef{
			linearUnit("米/秒", "m/s", 1),
			linearUnit("千米/小时", "km/h", 1/3.6),
			linearUnit("英里/小时", "mph", 0.44704),
			linearUnit("节", "kn", 1852/3600),
		},
	},
	{
		name: "面积", // 基准：平方米
		units: []unitDef{
			linearUnit("平方公里", "km²", 1e6),
			linearUnit("平方米", "m²", 1),
			linearUnit("平方分米", "dm²", 0.01),
			linearUnit("平方厘米", "cm²", 1e-4),
			linearUnit("公顷", "ha", 10000),
			linearUnit("亩", "亩", 2000.0/3),
			linearUnit("平方英尺", "ft²", 0.09290304),
		},
	},
	{
		name: "体积", // 基准：升
		units: []unitDef{
			linearUnit("立方米", "m³", 1000),
			linearUnit("升", "L", 1),
			linearUnit("毫升", "mL", 0.001),
			linearUnit("加仑(美)", "gal", 3.785411784),
			linearUnit("加仑(英)", "gal UK", 4.54609),
			linearUnit("立方英尺", "ft³", 0.028316846592),
		},
	},
	{
		name: "时间", // 基准：秒
		units: []unitDef{
			linearUnit("天", "d", 86400),
			linearUnit("小时", "h", 3600),
			linearUnit("分钟", "min", 60),
			linearUnit("秒", "s", 1),
			linearUnit("毫秒", "ms", 0.001),
		},
	},
	{
		name: "数据存储", // 基准：字节（二进制 1024）
		units: []unitDef{
			linearUnit("TB", "TB", 1<<40),
			linearUnit("GB", "GB", 1<<30),
			linearUnit("MB", "MB", 1<<20),
			linearUnit("KB", "KB", 1<<10),
			linearUnit("字节", "B", 1),
			linearUnit("比特", "bit", 0.125),
		},
	},
}

// formatConverted 格式化换算结果：保留合理有效数字并去除末尾多余的零。
func formatConverted(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		// 溢出/无效值：用 %g 兜底，避免显示 absurd 长数字
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	s := strconv.FormatFloat(v, 'g', 10, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

// convertValue 从 from 单位换算到 to 单位（先转基准单位，再转出）。
func convertValue(v float64, from, to unitDef) float64 {
	return to.fromBase(from.toBase(v))
}

// createConverterView 构建"换算"Tab 界面：通用单位换算。
// 视图状态（类别/单位/输入）全部为局部闭包变量，不污染全局 CalcState。
func createConverterView() fyne.CanvasObject {
	// 当前选择状态
	catIdx := 0
	fromIdx := 0
	toIdx := 1

	catNames := make([]string, len(converterCategories))
	for i, c := range converterCategories {
		catNames[i] = c.name
	}

	unitLabels := func(cat *categoryDef) []string {
		labels := make([]string, len(cat.units))
		for i, u := range cat.units {
			labels[i] = u.label()
		}
		return labels
	}

	// setSelect 设置选项并定位选中项（不触发 OnChanged，供初始化与类别切换使用）
	setSelect := func(s *widget.Select, labels []string, idx int) {
		s.SetOptions(labels)
		if idx >= 0 && idx < len(labels) {
			// fyne v2.7 中 SelectedIndex 是只读方法，直接赋值 Selected 字段
			// （与 SetSelectedIndex 内部一致，但不触发 OnChanged）
			s.Selected = labels[idx]
		}
		s.Refresh()
	}

	// 先声明控件（回调稍后赋值，避免闭包前向引用未声明变量）
	categorySelect := widget.NewSelect(catNames, nil)
	fromUnitSelect := widget.NewSelect([]string{}, nil)
	toUnitSelect := widget.NewSelect([]string{}, nil)
	inputEntry := widget.NewEntry()
	inputEntry.SetPlaceHolder("请输入数值")

	outputLabel := widget.NewLabel("—")
	outputLabel.TextStyle = fyne.TextStyle{Bold: true}
	outputLabel.Alignment = fyne.TextAlignTrailing

	// 初始化首个类别的单位选项与选中项
	initLabels := unitLabels(&converterCategories[catIdx])
	if len(initLabels) > 1 {
		toIdx = 1
	} else {
		toIdx = 0
	}
	setSelect(fromUnitSelect, initLabels, fromIdx)
	setSelect(toUnitSelect, initLabels, toIdx)

	// recalc 根据当前类别/单位/输入重算结果
	recalc := func() {
		cat := &converterCategories[catIdx]
		if fromIdx >= len(cat.units) || toIdx >= len(cat.units) {
			outputLabel.SetText("—")
			return
		}
		text := strings.TrimSpace(inputEntry.Text)
		if text == "" {
			outputLabel.SetText("—")
			return
		}
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			outputLabel.SetText("输入无效")
			return
		}
		outputLabel.SetText(formatConverted(convertValue(v, cat.units[fromIdx], cat.units[toIdx])))
	}

	// 类别切换：重置单位选择为新类别的默认项
	categorySelect.OnChanged = func(sel string) {
		for i, c := range converterCategories {
			if c.name == sel {
				catIdx = i
				break
			}
		}
		cat := &converterCategories[catIdx]
		labels := unitLabels(cat)
		fromIdx = 0
		toIdx = 1
		if len(cat.units) < 2 {
			toIdx = 0
		}
		setSelect(fromUnitSelect, labels, fromIdx)
		setSelect(toUnitSelect, labels, toIdx)
		recalc()
	}

	// 单位切换：按选中文本反查索引
	fromUnitSelect.OnChanged = func(sel string) {
		for i, o := range fromUnitSelect.Options {
			if o == sel {
				fromIdx = i
				break
			}
		}
		recalc()
	}
	toUnitSelect.OnChanged = func(sel string) {
		for i, o := range toUnitSelect.Options {
			if o == sel {
				toIdx = i
				break
			}
		}
		recalc()
	}

	inputEntry.OnChanged = func(string) { recalc() }

	// 布局
	title := widget.NewLabel("单位换算")
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Alignment = fyne.TextAlignCenter

	arrow := widget.NewLabel("↓")
	arrow.Alignment = fyne.TextAlignCenter

	body := container.NewVBox(
		title,
		widget.NewLabel("类别"),
		categorySelect,
		widget.NewLabel("源单位"),
		fromUnitSelect,
		inputEntry,
		arrow,
		widget.NewLabel("目标单位"),
		toUnitSelect,
		outputLabel,
	)

	// 顶部对齐 + 内边距，底部用 Spacer 填充剩余空间
	wrapped := container.NewPadded(body)
	return container.NewBorder(nil, nil, nil, nil,
		container.NewVBox(wrapped, layout.NewSpacer()))
}
