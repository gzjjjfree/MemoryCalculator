package main

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
)

func TestCalculate(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()

	// 局部状态，不污染全局 state（避免并行测试互相干扰）
	st := NewCalcState(testApp.NewWindow("Test Window"))

	tests := []struct {
		name     string
		input    string
		isRadian bool
		expected string
	}{
		{"Addition", "1+1", false, "2"},
		{"Subraction", "10-5.5", false, "4.5"},
		{"Multiplication", "2×3", false, "6"},
		{"Division", "4÷2", false, "2"},

		{"Percentage Simple", "100%", false, "1"},
		{"Percentage Addition", "50%+50%", false, "1"},
		{"Percentage Priority", "5÷2%", false, "0.025"},

		{"Power", "2^3", false, "8"},
		{"Square", "sqr(4)", false, "16"},
		{"Sqrt", "sqrt(9)", false, "3"},

		{"Sin DEG", "sin(30)", false, "0.5"},
		{"Cos DEG", "cos(60)", false, "0.5"},
		{"Tan DEG", "tan(45)", false, "1"},

		{"Sin RAD", "sin(π÷6)", true, "0.5"},
		{"Asin RAD", "asin(1)", true, "1.570796"},

		{"Constant Pi", "π", false, "3.141593"},
		{"Constant E", "e", false, "2.718282"},

		{"Division by Zero", "1÷0", false, "Error"},
		{"Invalid Sqrt", "sqrt(-1)", false, "Error"},
		{"Domain Error", "asin(2)", false, "Error"},
		{"Empty Input", "", false, "0"},

		// 回归 #5/#8：rune 安全与幂运算扩展
		{"Trailing Multibyte Op", "5×", false, "5"},
		{"Negative Exponent", "2^-3", false, "0.125"},
		{"Nested Paren Power", "(1+(2))^3", false, "27"},
		{"Trig Base Power", "sin(30)^2", false, "0.25"},
		{"Chained Power", "2^3^2", false, "512"},
		{"Negative Base Convention", "-2^2", false, "-4"},

		// 回归 #16：阶乘防护
		{"Fact Range", "fact(171)", false, "Error"},
		{"Fact Non-Integer", "fact(2.5)", false, "Error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st.isRadian.Set(tt.isRadian)
			got := st.Calculate(tt.input)
			if !compareResults(got, tt.expected) {
				t.Errorf("Input: %s (Rad:%v), Expected: %s, Got: %s",
					tt.input, tt.isRadian, tt.expected, got)
			}
		})
	}
}

// 回归 #5：多字节运算符（× ÷）的剥离必须按 rune 生效
func TestCheckLastOperator(t *testing.T) {
	cases := map[string]string{
		"5×": "5", "5÷": "5", "5+": "5", "abc": "abc", "": "",
	}
	for in, want := range cases {
		if got := checkLastOperator(in); got != want {
			t.Errorf("checkLastOperator(%q) = %q, want %q", in, got, want)
		}
	}
}

// 回归 #5：重复点击 × 应替换而非追加；尾部运算符按等号应得到有效结果
func TestOnTapDedupAndEqual(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnTap("5")
	st.OnTap("×")
	st.OnTap("×") // 第三次应替换第二个 ×，显示仍为 "5×"
	got, _ := st.display.Get()
	if got != "5×" {
		t.Fatalf("dedup: display = %q, want %q", got, "5×")
	}

	st.OnEqual()
	res, _ := st.result.Get()
	if res != "= 5" {
		t.Fatalf("equal with trailing ×: result = %q, want %q", res, "= 5")
	}
}

// 回归 #7：计算失败时界面显示 Error，不再残留过期结果
func TestOnErrorShowsError(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnTap("1")
	st.OnTap("÷")
	st.OnTap("0")
	st.OnEqual()

	res, _ := st.result.Get()
	if res != "= Error" {
		t.Fatalf("result = %q, want %q", res, "= Error")
	}
}

// compareResults：Error 精确匹配；数值按"绝对容差与大值相对容差取大"比较
func compareResults(got, expected string) bool {
	if got == expected {
		return true
	}
	if expected == "Error" || got == "Error" {
		return got == expected
	}
	fGot, err1 := strconv.ParseFloat(got, 64)
	fExp, err2 := strconv.ParseFloat(expected, 64)
	if err1 != nil || err2 != nil {
		return false
	}
	diff := math.Abs(fGot - fExp)
	tol := math.Max(1e-6, 1e-9*math.Max(math.Abs(fGot), math.Abs(fExp)))
	return diff <= tol
}

// --- 以下为审查修复的回归测试 ---

// 回归：x! 阶乘键应把末尾数字改写为 fact(N)，而非插入无法解析的字面量 "x!"
func TestOnAdvancedTapFactorial(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnTap("5")
	st.OnAdvancedTap("x!")

	got, _ := st.display.Get()
	if got != "fact(5)" {
		t.Fatalf("display = %q, want %q", got, "fact(5)")
	}
	res, _ := st.result.Get()
	if res != "= 120" {
		t.Fatalf("result = %q, want %q", res, "= 120")
	}
}

// 回归：1/x 键应插入 inv(，而非字面量 "1/x"（单独使用必然解析失败）
func TestOnAdvancedTapInv(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnAdvancedTap("1/x")

	got, _ := st.display.Get()
	if got != "inv(" {
		t.Fatalf("display = %q, want %q", got, "inv(")
	}
}

// 回归：结果模式下按函数键应开始新算式，而不是追加到旧算式后
func TestOnAdvancedTapResultModeFresh(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnTap("2")
	st.OnTap("+")
	st.OnTap("3")
	st.OnEqual() // 进入结果模式
	st.OnAdvancedTap("sin")

	got, _ := st.display.Get()
	if got != "sin(" {
		t.Fatalf("display = %q, want %q (fresh start in result mode)", got, "sin(")
	}
}

// 回归：退格清理反三角函数名——旧实现 "asin" 被 "sin" 后缀误截断成 "a"
func TestOnBackspaceInverseTrig(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnToggle2nd()        // 进入 2nd 模式
	st.OnAdvancedTap("sin") // 插入 "asin("
	before, _ := st.display.Get()
	if before != "asin(" {
		t.Fatalf("setup: display = %q, want %q", before, "asin(")
	}

	st.OnBackspace() // 删掉 "(" 后应整体清理 "asin"

	got, _ := st.display.Get()
	if got != "" {
		t.Fatalf("display = %q, want %q (full function name cleanup)", got, "")
	}
}

// 回归：结果模式下重复按 = 不应重复写入历史
func TestOnEqualNoDuplicateHistory(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnTap("2")
	st.OnTap("+")
	st.OnTap("3")
	st.OnEqual()
	st.OnEqual() // 重复按等号

	h, _ := st.history.Get()
	if n := strings.Count(h, "2+3 = 5"); n != 1 {
		t.Fatalf("history entry count = %d, want 1 (history=%q)", n, h)
	}
}

// 回归：单纯 "0" 按等号不应写入历史（避免垃圾条目）
func TestEqualZeroNotRecorded(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	st.OnTap("0")
	st.OnEqual()

	h, _ := st.history.Get()
	if strings.TrimSpace(h) != "" {
		t.Fatalf("history = %q, want empty (zero should not be recorded)", h)
	}
}

// 回归：常量 π/e 应使用全精度替换，而非 %f 的 6 位小数截断
func TestConstantPrecision(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	got := st.Calculate("π")
	f, err := strconv.ParseFloat(got, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	if math.Abs(f-math.Pi) > 1e-12 {
		t.Fatalf("π = %v, want within 1e-12 of math.Pi", f)
	}

	got = st.Calculate("e")
	f, err = strconv.ParseFloat(got, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	if math.Abs(f-math.E) > 1e-12 {
		t.Fatalf("e = %v, want within 1e-12 of math.E", f)
	}
}

// 回归：输入长度上限，防止超长算式导致解析耗时累积
func TestInputLengthCap(t *testing.T) {
	testApp := test.NewApp()
	defer testApp.Quit()
	st := NewCalcState(testApp.NewWindow("Test"))

	for i := 0; i < 300; i++ {
		st.OnTap("1")
	}
	got, _ := st.display.Get()
	if len(got) > maxExprLen {
		t.Fatalf("display length = %d, want <= %d", len(got), maxExprLen)
	}
}

// 回归：尾部幂符号 ^ 应按运算符剥离（5^ → 5），而非解析报错
func TestCheckLastOperatorCaret(t *testing.T) {
	if got := checkLastOperator("5^"); got != "5" {
		t.Fatalf("checkLastOperator(%q) = %q, want %q", "5^", got, "5")
	}
	if got := checkLastOperator("2^3^"); got != "2^3" {
		t.Fatalf("checkLastOperator(%q) = %q, want %q", "2^3^", got, "2^3")
	}
}

// 回归：括号补全辅助函数
func TestCompleteParens(t *testing.T) {
	cases := map[string]string{
		"1+(2*3": "1+(2*3)",
		"((1+2":  "((1+2))",
		"1+2":    "1+2",
		"sin(30": "sin(30)",
		"":       "",
	}
	for in, want := range cases {
		if got := completeParens(in); got != want {
			t.Errorf("completeParens(%q) = %q, want %q", in, got, want)
		}
	}
}
