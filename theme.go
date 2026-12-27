package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// --- 自定义主题 ---
type myTheme struct {
	fyne.Theme
	textSize        float32
	colorFont       color.Gray16
	colorBackground color.NRGBA
	colorNameShadow color.Alpha16
}

// 实现 Theme 接口的 Color 方法，根据颜色名称与主题变体返回对应的颜色。
// 深色模式下切换为亮色文字/深色底，保证对比度可读
func (m myTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameForegroundOnPrimary: // 主要颜色上的前景色（按钮文字等）
		if variant == theme.VariantDark {
			return color.Gray16{Y: 65535} // 深色模式用亮色文字
		}
		return m.colorFont

	case theme.ColorNamePrimary: // 主要颜色（按钮背景等）
		if variant == theme.VariantDark {
			return color.NRGBA{R: 45, G: 60, B: 95, A: 255} // 深色模式的按钮底色
		}
		return m.colorBackground // 浅色模式：淡蓝色背景

	case theme.ColorNameScrollBar: // 滚动条颜色
		return m.colorNameShadow // 让滚动条透明

	case theme.ColorNameShadow: // 滚动框上下边的阴影颜色
		return m.colorNameShadow // color.Alpha16{0}  // color.Transparent // 让滚动框上下边透明

	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

// 实现 Theme 接口的 Font 方法，直接使用默认主题的字体资源
func (m myTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

// 实现 Theme 接口的 Size 方法，根据大小名称返回对应的尺寸值
func (m myTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return m.textSize // 全局基础字体增大 (按键字体)
	case theme.SizeNameScrollBar:
		return 0 // 或者将滚动条宽度设为 0
	case BigFont:
		return 36
	case LargeFont:
		return 30
	case MediumFont:
		return 24
	case SmallFont:
		return 18
	case RichInputFont:
		return getRichInputFontSize()
	case LabelFont:
		return getLabelFontSize()
	case HistoryFont:
		return 18 // 历史列表固定字号，不受结果标签动态字号影响
	default:
		return theme.DefaultTheme().Size(name)
	}
}

// 实现 Theme 接口的 Icon 方法，直接使用默认主题的图标资源
func (m myTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

var (
	BigFont       fyne.ThemeSizeName = "BigFontSize"       // "BigFontSize 36"
	LargeFont     fyne.ThemeSizeName = "LargeFontSize"     // "BigFontSize 30"
	MediumFont    fyne.ThemeSizeName = "MediumFontSize"    //"MediumFontSize" 24
	SmallFont     fyne.ThemeSizeName = "SmallFontSize"     //"SmallFontSize" 18
	RichInputFont fyne.ThemeSizeName = "RichInputFontSize" //func getRichInputFontSize()
	LabelFont     fyne.ThemeSizeName = "LabelFontSize"     // "LabelFontSize" 14
	HistoryFont   fyne.ThemeSizeName = "HistoryFontSize"   // 历史列表固定 18
)
