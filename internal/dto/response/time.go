package response

import "time"

const dateTimeLayout = "2006-01-02 15:04:05"

// FormatDateTime renders timestamps exactly like the practicum contract:
// "2026-12-20 19:00:00" in the configured location (Asia/Jakarta).
func FormatDateTime(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return ""
	}
	return t.In(loc).Format(dateTimeLayout)
}

func FormatDateTimePtr(t *time.Time, loc *time.Location) *string {
	if t == nil {
		return nil
	}
	v := FormatDateTime(*t, loc)
	return &v
}
