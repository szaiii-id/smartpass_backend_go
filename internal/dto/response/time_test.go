package response

import (
	"testing"
	"time"
)

func TestFormatDateTimeMatchesContract(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	value := time.Date(2026, 12, 20, 19, 0, 0, 0, loc)
	if got := FormatDateTime(value, loc); got != "2026-12-20 19:00:00" {
		t.Fatalf("unexpected format: %s", got)
	}
	if got := FormatDateTime(time.Time{}, loc); got != "" {
		t.Fatalf("zero time should be empty, got %q", got)
	}
	if FormatDateTimePtr(nil, loc) != nil {
		t.Fatal("nil time pointer must stay nil")
	}
}
