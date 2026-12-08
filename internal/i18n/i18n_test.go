package i18n

import (
	"fmt"
	"testing"
)

func TestT(t *testing.T) {
	Add(map[string]string{"测试 %d 条": "test %d items"})
	if got := T("en", "测试 %d 条", 3); got != "test 3 items" {
		t.Fatal(got)
	}
	if got := T("zh", "测试 %d 条", 3); got != "测试 3 条" {
		t.Fatal(got)
	}
	if got := T("en", "没有英文 %s", "x"); got != "没有英文 x" {
		t.Fatal(got)
	}
	if Norm("en-US") != "en" || Norm("zh-CN") != "zh" || Norm("fr") != "" {
		t.Fatal("Norm")
	}
	err := fmt.Errorf("拉取失败：%w", Errorf("测试 %d 条", 2))
	if got := Text("en", err); got != "拉取失败：test 2 items" {
		t.Fatal(got)
	}
	if got := Text("zh", err); got != "拉取失败：测试 2 条" {
		t.Fatal(got)
	}
}
