package sandbox

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestCmdStackLimitJSON(t *testing.T) {
	const limit = 4 << 30
	for _, stack := range []int64{0, limit} {
		data, err := json.Marshal(Cmd{MemoryLimit: limit, StackLimit: stack})
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		got, present := fields["stackLimit"]
		if stack == 0 && present {
			t.Errorf("默认栈应省略 stackLimit，得到 %s", data)
		}
		if stack != 0 && string(got) != "4294967296" {
			t.Errorf("stackLimit 应按字节传递 4 GiB，得到 %s", data)
		}
	}
}

func TestStaleFileID(t *testing.T) {
	const id = "L3HKOTZD"
	err := errors.New(`沙箱返回 404: "file does not exist with id \"L3HKOTZD\": file not found"`)
	if !StaleFileID(err, id) {
		t.Fatal("应识别缓存产物失效")
	}
	if StaleFileID(err, "OTHER") {
		t.Fatal("错误里的 fileId 与当前缓存不一致时不应重编")
	}
	if StaleFileID(errors.New("sandbox unavailable"), id) {
		t.Fatal("其他沙箱错误不应触发重编")
	}
	if StaleFileID(nil, id) {
		t.Fatal("nil error 不应触发重编")
	}
}
