package password

import (
	"context"
	"testing"
)

func TestHashVerify(t *testing.T) {
	ctx := context.Background()
	h, err := Hash(ctx, "mật khẩu dài")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		pw, hash string
		want     bool
	}{{"mật khẩu dài", h, true}, {"mat khau dai", h, false}, {"anything", "", false}} {
		if ok, err := Verify(ctx, c.pw, c.hash); err != nil || ok != c.want {
			t.Errorf("Verify(%q) = %v, %v; want %v", c.pw, ok, err, c.want)
		}
	}
	if Check("bảymốt7") == nil || Check("tám ký t") != nil {
		t.Error("length is counted in characters")
	}
}
