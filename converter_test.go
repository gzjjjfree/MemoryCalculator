package main

import (
	"math"
	"testing"
)

// TestConvertValueLinear 验证线性单位换算（含往返一致性）。
func TestConvertValueLinear(t *testing.T) {
	m := linearUnit("米", "m", 1)
	km := linearUnit("公里", "km", 1000)
	in := linearUnit("英寸", "in", 0.0254)

	cases := []struct {
		desc string
		v    float64
		from unitDef
		to   unitDef
		want float64
	}{
		{"1km->m", 1, km, m, 1000},
		{"1m->km", 1, m, km, 0.001},
		{"1m->in", 1, m, in, 39.37007874015748},
		{"1in->m", 1, in, m, 0.0254},
	}
	for _, c := range cases {
		got := convertValue(c.v, c.from, c.to)
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: got %v, want %v", c.desc, got, c.want)
		}
	}
}

// TestConvertValueTemperature 验证温度仿射换算。
func TestConvertValueTemperature(t *testing.T) {
	c := unitDef{name: "摄氏度", symbol: "°C",
		toBase:   func(v float64) float64 { return v + 273.15 },
		fromBase: func(v float64) float64 { return v - 273.15 }}
	f := unitDef{name: "华氏度", symbol: "°F",
		toBase:   func(v float64) float64 { return (v + 459.67) * 5 / 9 },
		fromBase: func(v float64) float64 { return v*9/5 - 459.67 }}

	cases := []struct {
		desc string
		v    float64
		from unitDef
		to   unitDef
		want float64
	}{
		{"100C->F", 100, c, f, 212},
		{"0C->F", 0, c, f, 32},
		{"-40C->F", -40, c, f, -40},
		{"212F->C", 212, f, c, 100},
	}
	for _, cs := range cases {
		got := convertValue(cs.v, cs.from, cs.to)
		if math.Abs(got-cs.want) > 1e-9 {
			t.Errorf("%s: got %v, want %v", cs.desc, got, cs.want)
		}
	}
}

// TestFormatConverted 验证结果格式化：去除末尾零、保留合理精度。
func TestFormatConverted(t *testing.T) {
	cases := []struct {
		v    float64
		want string
	}{
		{1000, "1000"},
		{0.001, "0.001"},
		{212, "212"},
		{39.37007874015748, "39.37007874"},
		{1.5, "1.5"},
	}
	for _, c := range cases {
		got := formatConverted(c.v)
		if got != c.want {
			t.Errorf("formatConverted(%v): got %q, want %q", c.v, got, c.want)
		}
	}
}

// TestConverterCategoriesIntegrity 验证类别表完整性：
// 每个类别至少 2 个单位、类别内单位标签唯一、任意单位往返换算保持原值。
func TestConverterCategoriesIntegrity(t *testing.T) {
	if len(converterCategories) == 0 {
		t.Fatal("converterCategories 为空")
	}
	for _, cat := range converterCategories {
		if len(cat.units) < 2 {
			t.Errorf("类别 %q 单位数 < 2", cat.name)
			continue
		}
		seen := map[string]bool{}
		for _, u := range cat.units {
			l := u.label()
			if seen[l] {
				t.Errorf("类别 %q 单位标签重复: %q", cat.name, l)
			}
			seen[l] = true
		}
		// 往返一致性：每个单位 -> 类别首单位 -> 自身 应还原原值
		for _, u := range cat.units {
			const v = 123.456
			rt := convertValue(v, u, cat.units[0])
			rtBack := convertValue(rt, cat.units[0], u)
			if math.Abs(rtBack-v) > 1e-6*math.Abs(v)+1e-9 {
				t.Errorf("类别 %q 单位 %q 往返不一致: %v -> %v -> %v", cat.name, u.label(), v, rt, rtBack)
			}
		}
	}
}
