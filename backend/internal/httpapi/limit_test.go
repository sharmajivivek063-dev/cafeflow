package httpapi

import "testing"

func TestLimiterBounds(t *testing.T) {
	l := newLimiter(2, 2)
	if !l.allow("a") || !l.allow("a") || l.allow("a") || !l.allow("b") || l.allow("c") {
		t.Fatal("limiter did not enforce request and key bounds")
	}
}
