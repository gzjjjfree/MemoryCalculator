package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"github.com/gzjjjfree/MemoryCalculator/statusbar"
)

var state *CalcState

// appVersion 应用版本号，显示在界面左上角。
// 默认值需与 build.sh 的 APP_VERSION 保持同步；
// fyne-cross 构建时可通过 --ldflags "-X main.appVersion=x.y.z" 注入实际版本。
var appVersion = "1.1.5"

func main() {
	// 创建应用并设置自定义主题
	myApp := app.NewWithID("com.gzjjj.memorycalculator")
	myApp.Settings().SetTheme(&myTheme{Theme: theme.DefaultTheme(), textSize: 24})

	win := myApp.NewWindow("计算器")

	// 初始化全局状态
	state = NewCalcState(win)

	// 启动时同步加载历史（文件上限约 500KB，耗时可忽略）：
	// 消除"后台写 Builder 与 UI 读取竞争"的数据竞争；此时尚无并发访问，无需加锁
	if data := state.loadHistoryFromFile(); len(data) > 0 {
		state.allHistoryBuilder.Write(data)
	}

	// 创建UI界面
	ui := CreateUI(state)

	// 创建一个Stack容器，底层是原来的计算器界面，顶层是平摊提示框（初始隐藏）
	state.scoreOverlay = container.NewStack()
	state.scoreOverlay.Hide()
	contentStack := container.NewStack(
		ui,                 // 底层：原来的计算器全部界面
		state.scoreOverlay, // 顶层：平时隐藏，触发时显示的平摊提示框
	)
	win.SetContent(contentStack)

	win.Resize(fyne.NewSize(360, 640))

	// Android 状态栏适配：让顶部电量、网络等图标始终保持可见（深色图标 + 浅色背景），
	// 并在应用启动/回到前台时重新应用，防止系统重置后图标消失。
	// 非 Android 平台为空操作（statusbar_stub.go）。
	statusbar.AdaptStatusBar(myApp)

	// 当应用退到后台（例如按了 Home 键），或者被系统停止时触发保存
	myApp.Lifecycle().SetOnExitedForeground(func() {
		state.saveHistoryToFile()
	})
	myApp.Lifecycle().SetOnStopped(func() {
		state.saveHistoryToFile()
	})

	win.ShowAndRun()
}
