package main

import (
	"math"
	"strconv"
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
