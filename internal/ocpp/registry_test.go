package ocpp

import (
	"fmt"
	"sync"
	"testing"
)

func TestRegistryConcurrency(t *testing.T) {
	reg := NewRegistry()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprintf("CP-%02d", n)
			reg.Add(id)
			_ = reg.Has(id)
			_ = reg.Count()
			if n%2 == 0 {
				reg.Remove(id)
			}
		}(i)
	}
	wg.Wait()

	if reg.Count() != 16 {
		t.Fatalf("Count() = %d, want 16", reg.Count())
	}
}
