package pool

import "testing"

type resettable struct{}

func (*resettable) Reset() {}

func TestGetWithoutFactory(t *testing.T) {
	p := New[*resettable](nil)
	if item := p.Get(); item != nil {
		t.Fatalf("Get() = %v, want nil", item)
	}
}
