package cli

import (
	"testing"
	"time"
)

func TestTimeFormatsUnixSeconds(t *testing.T) {
	const sec = int64(1785375773)
	want := time.Unix(sec, 0).Format("2006-01-02 15:04")
	if got := Time(sec); got != want {
		t.Errorf("Time(%d) = %q, want %q", sec, got, want)
	}
	if got := Time(0); got != "-" {
		t.Errorf("Time(0) = %q, want -", got)
	}
}
