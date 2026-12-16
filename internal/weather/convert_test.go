package weather

import "testing"

func TestConvert(t *testing.T) {
	got := Convert(28.5)
	want := Temperatures{C: 28.5, F: 83.3, K: 301.5}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
