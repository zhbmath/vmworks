package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBinaryFrameRoundTrip(t *testing.T) {
	payload := []byte("hello \x00 world")
	frame := EncodeBinary("abc123XYZ", payload)
	id, got, err := DecodeBinary(frame)
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if id != "abc123XYZ" {
		t.Fatalf("流 ID 不一致: %q", id)
	}
	if string(got) != string(payload) {
		t.Fatalf("载荷不一致: %q", got)
	}
}

func TestBinaryFrameEmptyPayload(t *testing.T) {
	id, got, err := DecodeBinary(EncodeBinary("s1", nil))
	if err != nil {
		t.Fatal(err)
	}
	if id != "s1" || len(got) != 0 {
		t.Fatalf("空载荷解析异常: %q %v", id, got)
	}
}

func TestDecodeBinaryShort(t *testing.T) {
	if _, _, err := DecodeBinary(nil); err == nil {
		t.Fatal("空数据应当返回错误")
	}
	if _, _, err := DecodeBinary([]byte{5, 'a'}); err == nil {
		t.Fatal("长度不足应当返回错误")
	}
}

// VMHardware 的直通列表必须能表达「清空」：空数组要原样编码，nil 才表示不修改。
func TestVMHardwareHostDevsMarshal(t *testing.T) {
	b, err := json.Marshal(VMHardware{HostDevs: []HostDev{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"hostdevs":[]`) {
		t.Fatalf("空直通列表不应被省略: %s", b)
	}
	b, err = json.Marshal(VMHardware{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"hostdevs":null`) {
		t.Fatalf("未设置直通时应编码为 null: %s", b)
	}
}

func TestMessageEncodeDecode(t *testing.T) {
	m, err := NewID(TypeExecReq, "req-1", ExecReq{Command: "uptime", TimeoutSec: 10})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back Message
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Type != TypeExecReq || back.ID != "req-1" {
		t.Fatalf("信封字段丢失: %+v", back)
	}
	var req ExecReq
	if err := back.Decode(&req); err != nil {
		t.Fatal(err)
	}
	if req.Command != "uptime" || req.TimeoutSec != 10 {
		t.Fatalf("负载解析错误: %+v", req)
	}
}
