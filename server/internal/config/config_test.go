package config

import (
	"reflect"
	"testing"
)

func TestSandboxBudget(t *testing.T) {
	t.Setenv("SOJ_SANDBOX_MEM_LIMIT", "")
	t.Setenv("SOJ_SANDBOX_MEM_RESERVE", "")
	if n, err := Load().SandboxBudget(); err != nil || n != 7<<30 {
		t.Fatalf("默认应留出 1 GiB，实际预算 %d，错误 %v", n, err)
	}
	for _, tc := range []struct {
		total, reserve string
		want           int64
	}{
		{"3g", "512MB", 2560 << 20},
		{"2147483648", "1024k", (2 << 30) - (1 << 20)},
		{"8g", "0", 0},
		{"8g", "8g", 0},
		{"8g", "9g", 0},
		{"8g", "-1", 0},
		{"unlimited", "1g", 0},
		{"8589934592g", "1g", 0},
	} {
		t.Setenv("SOJ_SANDBOX_MEM_LIMIT", tc.total)
		t.Setenv("SOJ_SANDBOX_MEM_RESERVE", tc.reserve)
		n, err := Load().SandboxBudget()
		if n != tc.want || (err == nil) != (tc.want > 0) {
			t.Errorf("总额 %s 预留 %s 得到 %d，错误 %v，期望 %d", tc.total, tc.reserve, n, err, tc.want)
		}
	}
}

// parseTrustedProxies（v0.13）：none 关闭解析、* 放开全部、常规逗号分隔去空白。
func TestParseTrustedProxies(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"none", nil},
		{"NONE", nil},
		{"*", []string{"0.0.0.0/0", "::/0"}},
		{"127.0.0.1", []string{"127.0.0.1"}},
		{"127.0.0.1,::1", []string{"127.0.0.1", "::1"}},
		{" 10.0.0.0/8 , 172.16.0.0/12 ,", []string{"10.0.0.0/8", "172.16.0.0/12"}},
	}
	for _, tc := range cases {
		if got := parseTrustedProxies(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseTrustedProxies(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
