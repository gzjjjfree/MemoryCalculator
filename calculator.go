package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/Knetic/govaluate"
)

// eWordRe 预编译：匹配独立常量 e（\b 防止误伤 exp、函数名等），避免每次计算重复编译
var eWordRe = regexp.MustCompile(`\be\b`)

// maxExprLen 算式最大长度：govaluate 每次按键都会重新解析整个算式（O(n)/次），
// 无上限时长表达式会造成解析耗时累积与深层括号递归风险（DoS），故限制输入长度。
const maxExprLen = 200

// trailingNumRe 匹配算式末尾的数字（含小数），供 x! 阶乘键定位作用对象
var trailingNumRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)$`)

// completeParens 自动补全未闭合的括号，防止 govaluate 解析报错。
// OnEqual 与 computeExpression 共用，避免两处重复维护补全逻辑。
func completeParens(expr string) string {
	leftCount := strings.Count(expr, "(")
	rightCount := strings.Count(expr, ")")
	if leftCount > rightCount {
		expr += strings.Repeat(")", leftCount-rightCount)
	}
	return expr
}

// 处理按键输入的核心函数
func (s *CalcState) OnTap(char string) {
	// 如果处于拦截模式，将按键传给临时函数，不执行计算逻辑
	if s.isInterceptingForScore && s.onScoreInput != nil {
		s.onScoreInput(char)
		return
	}

	// 获取当前是否处于结果模式（结果模式下输入算式会重置当前输入）
	isResultMode, _ := s.isResultMode.Get()

	// 如果当前是结果模式，点击 % 则运行特定函数, 不执行计算逻辑
	if char == "%" && isResultMode {
		s.displayScore()
		return
	}

	current, _ := s.display.Get()

	// 防止第一个字符就是运算符 (除了减号表示负数)
	if current == "" && s.isNewNumber {
		if strings.ContainsAny(char, "+×÷)^%") {
			return
		}
	}

	// 如果是新数字开始，重置加粗状态
	if s.isNewNumber {
		// 如果新输入的字符是运算符，且当前结果可复用（数值型），则保留结果作为新输入的开头
		result, _ := s.result.Get()
		current = ""
		if result != "0" && strings.ContainsAny(char, "+-×÷)") {
			trimmed := strings.TrimPrefix(result, "= ")
			if _, err := strconv.ParseFloat(trimmed, 64); err == nil {
				current = trimmed
			}
		}
		// 输入长度上限：超长算式忽略后续按键，避免解析耗时累积
		if len(current)+len(char) > maxExprLen {
			return
		}
		s.isResultMode.Set(false)
		s.display.Set(current + char)
		s.isNewNumber = false
		return
	} else {
		// 处理重复点击运算符：末位已是运算符时替换它。
		// 按 rune 判断，× ÷ 等多字节字符同样生效（旧实现按字节截取会失效）
		rCur := []rune(current)
		if len(rCur) > 0 && strings.ContainsAny(char, "+-×÷^") &&
			strings.ContainsAny(string(rCur[len(rCur)-1]), "+-×÷^") {
			s.display.Set(string(rCur[:len(rCur)-1]) + char)
			return
		}
		// 输入长度上限
		if len(current)+len(char) > maxExprLen {
			return
		}
		s.display.Set(current + char)
	}

	// 实时更新结果
	newEq, _ := s.display.Get()
	res := s.Calculate(newEq)
	if res != "" {
		s.result.Set("= " + res)
	}
}

// 处理清除键
func (s *CalcState) OnClear() {
	// 如果处于拦截模式，将按键传给临时函数，不执行计算逻辑
	if s.isInterceptingForScore && s.onScoreInput != nil {
		s.onScoreInput("C")
		return
	}

	current, _ := s.display.Get()
	completed := completeParens(current)
	finalRes := s.Calculate(completed)
	// 只有当有实际输入且结果有效时才存入历史，避免空行与无效条目
	if !s.isNewNumber && current != "0" && current != "" && finalRes != "" && finalRes != "Error" {
		cleaned := checkLastOperator(completed)

		newHistory, _ := updateFontSizeBasedOnWidth(cleaned + " = " + finalRes) // 更新字体大小和换行状态
		s.appendHistoryLine(newHistory)

		s.recordToHistory(cleaned, finalRes) // 追加到历史记录中
	}

	s.display.Set("")
	s.result.Set("0")

	s.isNewNumber = true
	setIsChangeRow(false)
	s.isResultMode.Set(true)
}

// 处理等号键
func (s *CalcState) OnEqual() {
	// 如果处于拦截模式，将按键传给临时函数，不执行计算逻辑
	if s.isInterceptingForScore && s.onScoreInput != nil {
		s.onScoreInput("=")
		return
	}

	// 结果模式下重复按 = 直接返回：算式未变化，避免重复写入历史记录
	isResultMode, _ := s.isResultMode.Get()
	if isResultMode {
		return
	}

	current, _ := s.display.Get()
	// 重置可能残留的换行状态（例如上次计算出错时未清理），防止影响本次历史排版
	setIsChangeRow(false)

	// 自动补全未闭合的括号 (防止 govaluate 报错)
	completed := completeParens(current)

	finalRes := s.Calculate(completed)
	if finalRes == "" {
		finalRes = "Error" // 解析失败与求值失败统一为 Error，界面不再残留过期结果
	}
	s.result.Set("= " + finalRes)

	// 计算有效、有实际内容且非单纯 "0" 时才写入历史并进入结果模式
	if finalRes != "Error" && strings.TrimSpace(current) != "" && current != "0" {
		cleaned := checkLastOperator(completed)

		newHistory, _ := updateFontSizeBasedOnWidth(cleaned + " = " + finalRes) // 更新字体大小和换行状态
		s.appendHistoryLine(newHistory)

		s.recordToHistory(cleaned, finalRes) // 追加到历史记录中
		s.isNewNumber = true
		setIsChangeRow(false)
		s.isResultMode.Set(true)
	}
}

// Calculate 读取弧度模式后委托给纯函数，便于独立测试与复用
func (s *CalcState) Calculate(equation string) string {
	isRad, _ := s.isRadian.Get()
	return computeExpression(equation, isRad)
}

// computeExpression 纯计算：不依赖任何 UI 状态，isRad 由调用方传入
func computeExpression(equation string, isRad bool) string {
	if equation == "" || equation == "0" {
		return "0"
	}
	// 防御性长度上限（UI 层已限制输入，此处兜底外部调用）
	if len(equation) > maxExprLen {
		return "Error"
	}

	equation = checkLastOperator(equation)

	// 安全符号替换与自动补全
	exprStr := equation
	exprStr = strings.ReplaceAll(exprStr, "×", "*")
	exprStr = strings.ReplaceAll(exprStr, "÷", "/")
	exprStr = strings.ReplaceAll(exprStr, "%", "*0.01")   // 修复百分号
	exprStr = strings.ReplaceAll(exprStr, "1/x(", "inv(") // 修复倒数函数
	// 常量用全精度替换：%f 默认只保留 6 位小数，会引入 ~1e-7 的误差；
	// 'f', -1 输出最短可精确往返的十进制表示
	exprStr = replaceConstant(exprStr, "π", strconv.FormatFloat(math.Pi, 'f', -1, 64))
	exprStr = replaceConstant(exprStr, "e", strconv.FormatFloat(math.E, 'f', -1, 64))
	exprStr = replacePower(exprStr)

	// 自动补全未闭合的括号 (防止 govaluate 报错)
	exprStr = completeParens(exprStr)

	// 高级函数映射：统一做参数个数与类型检查，非法输入返回错误而非静默 0
	functions := map[string]govaluate.ExpressionFunction{
		"sin": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			if !isRad { // 角度模式先转弧度
				val = val * math.Pi / 180
			}
			return math.Sin(val), nil
		},
		"asin": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok || val < -1 || val > 1 {
				return nil, errors.New("Domain Error")
			}
			res := math.Asin(val)
			if !isRad {
				res = res * 180 / math.Pi
			}
			return res, nil
		},
		"cos": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			if !isRad {
				val = val * math.Pi / 180
			}
			return math.Cos(val), nil
		},
		"acos": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok || val < -1 || val > 1 {
				return nil, errors.New("Domain Error")
			}
			res := math.Acos(val)
			if !isRad {
				res = res * 180 / math.Pi
			}
			return res, nil
		},
		"tan": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			if !isRad {
				val = val * math.Pi / 180
			}
			return math.Tan(val), nil
		},
		"atan": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			res := math.Atan(val)
			if !isRad {
				res = res * 180 / math.Pi
			}
			return res, nil
		},
		"sqrt": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			return math.Sqrt(val), nil // 负数产生 NaN，由下方统一转为 Error
		},
		"lg": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			return math.Log10(val), nil // 非正数产生 ±Inf，统一转为 Error
		},
		"ln": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			return math.Log(val), nil
		},
		"pow": func(args ...any) (any, error) {
			if len(args) < 2 {
				return nil, errors.New("pow requires 2 arguments")
			}
			a, ok1 := args[0].(float64)
			b, ok2 := args[1].(float64)
			if !ok1 || !ok2 {
				return nil, errors.New("Domain Error")
			}
			return math.Pow(a, b), nil
		},
		"pow10": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			return math.Pow(10, val), nil
		},
		"exp": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			return math.Exp(val), nil
		},
		"sqr": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			return val * val, nil
		},
		"fact": func(args ...any) (any, error) {
			val, ok := numArg(args)
			// 上限 170：超过则 float64 溢出为 +Inf；非整数阶乘无定义。
			// 同时避免大参数导致主线程长时间循环（DoS）
			if !ok || val < 0 || val != math.Trunc(val) || val > 170 {
				return nil, errors.New("Domain Error")
			}
			res := 1.0
			for i := 2.0; i <= val; i++ {
				res *= i
			}
			return res, nil
		},
		"inv": func(args ...any) (any, error) {
			val, ok := numArg(args)
			if !ok {
				return nil, errors.New("Domain Error")
			}
			if val == 0 {
				return nil, errors.New("Division by zero")
			}
			return 1.0 / val, nil
		},
	}

	expression, err := govaluate.NewEvaluableExpressionWithFunctions(exprStr, functions)
	if err != nil {
		return "" // 解析失败：调用方（OnEqual）统一映射为 Error
	}

	res, err := expression.Evaluate(map[string]any{})
	if err != nil {
		return "Error"
	}
	f, ok := res.(float64)
	if !ok {
		return "Error"
	}
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return "Error" // 例如 1/0 → +Inf，统一转为 Error
	}
	// 格式化输出，如果是整数则不带小数点
	return fmt.Sprintf("%g", res)
}

// numArg 取出单个数值参数，参数缺失或类型不符时返回 false
func numArg(args []any) (float64, bool) {
	if len(args) < 1 {
		return 0, false
	}
	v, ok := args[0].(float64)
	return v, ok
}

// replaceConstant 安全替换常量：π 直接整串替换；e 仅替换单词边界的独立常量
func replaceConstant(expr, symbol, value string) string {
	if symbol == "π" {
		return strings.ReplaceAll(expr, "π", value)
	}
	return eWordRe.ReplaceAllString(expr, value)
}

// isDigitOrDot / isASCIILetter 供幂运算扫描器使用（表达式预处理后仅含 ASCII 数字、括号、运算符与函数名）
func isDigitOrDot(c byte) bool  { return (c >= '0' && c <= '9') || c == '.' }
func isASCIILetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// replacePower 将 a^b 改写为 pow(a,b)。
// 底数支持：数字串、平衡括号组（可含嵌套）、函数调用（如 sin(30)^2）；
// 指数支持：带符号数字、括号组、函数调用。幂为右结合：2^3^2 = pow(2,pow(3,2))。
// 底数不吸收前导负号，保持 -2^3 = -(2^3) 的数学约定。
// 无法识别的模式原样保留，交由 govaluate 报错（上层统一显示 Error）。
func replacePower(expr string) string {
	i := strings.IndexByte(expr, '^')
	if i < 0 {
		return expr
	}
	baseStart, okBase := scanBackBase(expr, i)
	if !okBase {
		return expr
	}
	expStart := i + 1
	_, okExp := scanForwardExp(expr, expStart)
	if !okExp {
		return expr
	}
	// 右结合：指数及其后的全部内容交由递归处理并整体作为指数，不再重复拼接尾部
	// （govaluate 会把残留的 ^ 当作按位异或，产生错误结果）
	return expr[:baseStart] + "pow(" + expr[baseStart:i] + "," + replacePower(expr[expStart:]) + ")"
}

// scanBackBase 从 caret 位置向左识别底数，返回其起始下标
func scanBackBase(s string, caret int) (int, bool) {
	j := caret - 1
	if j < 0 {
		return 0, false
	}
	switch {
	case s[j] == ')':
		// 平衡括号组：向左配对到对应的 '('
		depth := 0
		for k := j; k >= 0; k-- {
			switch s[k] {
			case ')':
				depth++
			case '(':
				depth--
				if depth == 0 {
					start := k
					// 函数名并入底数：sin(30)^2 → pow(sin(30),2)
					for start > 0 && isASCIILetter(s[start-1]) {
						start--
					}
					return start, true
				}
			}
		}
		return 0, false
	case isDigitOrDot(s[j]):
		// 数字串（不含前导符号）
		start := j
		for start > 0 && isDigitOrDot(s[start-1]) {
			start--
		}
		return start, true
	}
	return 0, false
}

// scanForwardExp 从 pos 位置向右识别指数（可带符号），返回其结束下标（不含）
func scanForwardExp(s string, p int) (int, bool) {
	if p >= len(s) {
		return 0, false
	}
	q := p
	if s[q] == '+' || s[q] == '-' {
		q++
	}
	if q >= len(s) {
		return 0, false
	}
	switch {
	case s[q] == '(':
		return scanBalancedGroup(s, q)
	case isASCIILetter(s[q]):
		// 函数调用作为指数：sin(3) 等
		for q < len(s) && isASCIILetter(s[q]) {
			q++
		}
		if q >= len(s) || s[q] != '(' {
			return 0, false
		}
		return scanBalancedGroup(s, q)
	case isDigitOrDot(s[q]):
		for q < len(s) && isDigitOrDot(s[q]) {
			q++
		}
		return q, true
	}
	return 0, false
}

// scanBalancedGroup 识别从 open 位置开始的平衡括号组，返回组结束下标（不含）
func scanBalancedGroup(s string, open int) (int, bool) {
	depth := 0
	for k := open; k < len(s); k++ {
		switch s[k] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return k + 1, true
			}
		}
	}
	return 0, false
}

// 处理退格键
func (s *CalcState) OnBackspace() {
	// 如果处于拦截模式，将按键传给临时函数，不执行计算逻辑
	if s.isInterceptingForScore && s.onScoreInput != nil {
		s.onScoreInput("⌫")
		return
	}

	// 结果模式下退格直接回到输入模式
	isResult, _ := s.isResultMode.Get()
	if isResult {
		s.isResultMode.Set(false)
		s.isNewNumber = false
		return
	}

	current, _ := s.display.Get()
	if current == "0" || current == "" {
		return
	}

	// 使用 rune 处理多字节字符
	runes := []rune(current)

	if len(runes) <= 1 { // 只剩一个字符，退格后清空
		s.display.Set("")
		s.result.Set("= 0")
		setIsChangeRow(false) // 重置换行状态
		return
	}

	// 删掉最后一个字符
	newEq := string(runes[:len(runes)-1])
	// 自动清理残余函数名（如输入了 sin( 删掉 ( 后一并去掉 sin）。
	// 必须覆盖全部函数且按最长优先匹配：旧列表缺失 asin/acos/atan/exp 等，
	// 且 "asin" 会被 "sin" 后缀误截断成 "a"
	for _, fn := range []string{"asin", "acos", "atan", "sqrt", "fact", "pow10", "pow", "exp", "sqr", "inv", "sin", "cos", "tan", "lg", "ln"} {
		if strings.HasSuffix(newEq, fn) {
			newEq = strings.TrimSuffix(newEq, fn)
			break
		}
	}

	// 清理残余的换行符（"\n" 为单字节，按字节切片安全）
	lastNewlineIdx := strings.LastIndexAny(newEq, "\n")
	if lastNewlineIdx != -1 {
		newEq = newEq[:lastNewlineIdx] + newEq[lastNewlineIdx+1:]
	}

	setIsChangeRow(false)
	s.display.Set(newEq)

	// 更新实时预览
	res := s.Calculate(newEq)
	if res != "" {
		s.result.Set("= " + res)
	} else {
		s.result.Set("0")
	}
}

// 切换大布局的动作
func (s *CalcState) OnGoBigGrid() {
	s.isNewNumber = true
	if ok, _ := s.isCalcBig.Get(); ok {
		s.isCalcBig.Set(false)
	} else {
		s.isCalcBig.Set(true)
	}
}

// 处理高级函数按钮的输入
func (s *CalcState) OnAdvancedTap(op string) {
	// 平摊拦截模式下，高级键同样交给拦截回调处理（回调只响应数字/C/⌫，其余忽略）
	if s.isInterceptingForScore && s.onScoreInput != nil {
		s.onScoreInput(op)
		return
	}

	is2nd, _ := s.is2ndMode.Get()
	isResult, _ := s.isResultMode.Get()
	current, _ := s.display.Get()

	// x! 为后缀运算：作用于算式末尾的数字（结果模式下作用于结果值）。
	// 旧实现把字面量 "x!" 追加进算式，govaluate 无法解析，按钮永远报错。
	if op == "x!" {
		base := current
		if isResult {
			r, _ := s.result.Get()
			base = strings.TrimPrefix(r, "= ")
		}
		m := trailingNumRe.FindStringSubmatch(base)
		if m == nil {
			return // 末尾没有数字，忽略本次按键
		}
		newEq := strings.TrimSuffix(base, m[0]) + "fact(" + m[0] + ")"
		if len(newEq) > maxExprLen {
			return
		}
		s.isNewNumber = false
		s.isResultMode.Set(false)
		s.display.Set(newEq)
		res := s.Calculate(newEq)
		if res != "" {
			s.result.Set("= " + res)
		}
		return
	}

	// 注意：这里的 key 必须和你按钮初始化的 text 一致
	opMapping := map[string]string{
		"sin": "sin(", "cos": "cos(", "tan": "tan(",
		"lg": "lg(", "ln": "ln(", "√x": "sqrt(",
		"1/x": "inv(", // 修复：旧实现插入字面量 "1/x"，仅 "1/x(" 会被替换，按钮单独使用必然报错
	}

	// 如果是 2nd 模式，映射到对应的反函数或二次幂
	secondMapping := map[string]string{
		"sin": "asin(", "cos": "acos(", "tan": "atan(",
		"lg": "pow10(", "ln": "exp(", "√x": "sqr(",
	}

	var toAdd string
	if is2nd {
		if val, ok := secondMapping[op]; ok {
			toAdd = val
		} else if val, ok := opMapping[op]; ok {
			toAdd = val // 2nd 无反函数时退回普通映射（如 1/x、π、e）
		} else {
			toAdd = op
		}
	} else {
		if val, ok := opMapping[op]; ok {
			toAdd = val
		} else {
			toAdd = op
		}
	}

	// 结果模式下按函数键视为开始新算式，而不是追加到旧算式之后
	if isResult {
		current = ""
	}
	if len(current)+len(toAdd) > maxExprLen {
		return
	}

	s.isNewNumber = false
	s.isResultMode.Set(false)
	s.display.Set(current + toAdd)

	newEq, _ := s.display.Get()
	// 刚输入完函数名（以 "(" 结尾）时不显示即时预览
	if strings.HasSuffix(newEq, "(") {
		return
	}

	// 实时预览
	res := s.Calculate(newEq)
	if res != "" {
		s.result.Set("= " + res)
	}
}

// 切换 DEG/RAD 的动作
func (s *CalcState) OnDegToRad() {
	isRad, _ := s.isRadian.Get()
	s.isRadian.Set(!isRad)

	// 切换后重新计算一次，刷新预览
	current, _ := s.display.Get()
	res := s.Calculate(current)
	if res == "" {
		res = "Error"
	}
	s.result.Set("= " + res)
}

// 切换 2nd 状态的动作
func (s *CalcState) OnToggle2nd() {
	val, _ := s.is2ndMode.Get()
	s.is2ndMode.Set(!val)
}

// 最后一个字符为运算符（含多字节 × ÷ 与幂符号 ^）时删除它；按 rune 处理
func checkLastOperator(equation string) string {
	r := []rune(equation)
	if len(r) == 0 {
		return equation
	}
	if strings.ContainsAny(string(r[len(r)-1]), "+-×÷^") {
		return string(r[:len(r)-1])
	}
	return equation
}

// maxShareTotal：可平摊总分上限（含 600，对齐常见考试满分场景），超出则拒绝平摊
const maxShareTotal = 600

// 显示平摊分数的界面
func (s *CalcState) displayScore() {
	result, _ := s.result.Get()
	scoreStr := strings.TrimPrefix(result, "= ")
	scoreFloat, err := strconv.ParseFloat(scoreStr, 64)
	if err != nil {
		s.result.Set("该结果无法平摊") // 给出明确反馈而非静默失败；返回按钮会恢复原结果
		return
	}
	// 先用浮点比较做范围防护：超大结果（如 1e300）转 int 属实现相关行为，可能得到负数
	if scoreFloat < 0 || scoreFloat > maxShareTotal {
		s.result.Set("分数不在可平摊范围内")
		return
	}
	totalScore := int(scoreFloat)

	if totalScore <= 0 {
		s.result.Set("分数不在可平摊范围内")
		return
	}

	// closeOverlay 统一收口浮层关闭逻辑：解除拦截、恢复原结果与结果模式
	closeOverlay := func() {
		s.isInterceptingForScore = false
		s.onScoreInput = nil // 清空回调，避免闭包长期持有 binding 引用
		s.scoreOverlay.Hide()
		s.result.Set(result)
		s.isResultMode.Set(true)
	}

	peopleInput := binding.NewString()
	peopleInput.Set("")

	// 定义核心计算逻辑
	updatePreview := func() {
		val, _ := peopleInput.Get()
		if val == "" {
			s.result.Set(fmt.Sprintf("总分:%d | 请输入人数", totalScore))
			s.isResultMode.Set(false)
			return
		}

		num, err := strconv.Atoi(val)
		if err != nil || num <= 0 {
			s.result.Set("人数无效")
			s.isResultMode.Set(false)
			return
		}

		// 计算平均分和余数
		base := totalScore / num
		rem := totalScore % num
		var finalStr string
		if rem == 0 {
			finalStr = fmt.Sprintf("总分:%d | %d人%d分  ", totalScore, num, base)
		} else {
			finalStr = fmt.Sprintf("总分:%d | %d人%d分, %d人%d分  ",
				totalScore, rem, base+1, num-rem, base)
		}
		s.result.Set(finalStr)
		s.isResultMode.Set(false)
	}

	// 监听输入变化实现实时预览
	peopleInput.AddListener(binding.NewDataListener(func() {
		updatePreview()
	}))

	displayLabel := widget.NewLabelWithData(peopleInput)
	displayLabel.Alignment = fyne.TextAlignCenter
	displayLabel.TextStyle = fyne.TextStyle{Bold: true}

	title := widget.NewLabel("请输入平摊人数")
	title.Alignment = fyne.TextAlignCenter

	btnCancel := widget.NewButton("返回", closeOverlay)

	btnReset := widget.NewButton("重置", func() {
		peopleInput.Set("") // 清空输入，触发监听器更新预览
	})

	cardContent := container.NewVBox(
		title,
		container.NewPadded(displayLabel),
		container.NewHBox(layout.NewSpacer(), layout.NewSpacer(), btnCancel, layout.NewSpacer(), btnReset, layout.NewSpacer(), layout.NewSpacer()),
	)

	cardBackground := canvas.NewRectangle(theme.BackgroundColor())
	cardBackground.SetMinSize(fyne.NewSize(360, 150))
	card := container.NewStack(cardBackground, cardContent)

	s.scoreOverlay.Objects = []fyne.CanvasObject{
		container.NewVBox(
			layout.NewSpacer(),
			container.NewCenter(card),
			layout.NewSpacer(),
			layout.NewSpacer(),
			layout.NewSpacer(),
			layout.NewSpacer(),
			layout.NewSpacer(),
			layout.NewSpacer(),
			layout.NewSpacer(),
		),
	}
	s.scoreOverlay.Refresh()
	s.scoreOverlay.Show()

	// 接管输入
	s.isInterceptingForScore = true
	s.onScoreInput = func(char string) {
		current, _ := peopleInput.Get()
		if char >= "0" && char <= "9" {
			// 限制人数长度防止溢出
			if len(current) < 3 {
				peopleInput.Set(current + char)
			}
		} else if char == "C" {
			closeOverlay()
		} else if char == "⌫" {
			if current != "" {
				runes := []rune(current)
				newVal := string(runes[:len(runes)-1])
				peopleInput.Set(newVal)
			}
		}
	}
}
