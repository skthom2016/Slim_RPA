package cronspec

import "testing"

func TestOnceAt(t *testing.T) {
	for _, c := range []struct{ wall, zone, want, norm string }{
		{"2026-12-07T12:20", "Asia/Kolkata", "2026-12-07T06:50:00Z", "2026-12-07T12:20"},
		{"2026-12-07 12:20", "Asia/Kolkata", "2026-12-07T06:50:00Z", "2026-12-07T12:20"},
		{"2026-12-07T12:20:00", "UTC", "2026-12-07T12:20:00Z", "2026-12-07T12:20"},
		// Clocks go forward from 01:00 to 02:00 in London: 01:30 does not exist and runs at 02:30 BST.
		{"2026-03-29T01:30", "Europe/London", "2026-03-29T01:30:00Z", "2026-03-29T01:30"},
		// Clocks go back at 02:00 in London: 01:30 happens twice and is the first of the two.
		{"2026-10-25T01:30", "Europe/London", "2026-10-25T00:30:00Z", "2026-10-25T01:30"},
	} {
		got, norm, err := OnceAt(c.wall, c.zone)
		if err != nil {
			t.Errorf("%s %s: %v", c.wall, c.zone, err)
			continue
		}
		if Format(got) != c.want || norm != c.norm {
			t.Errorf("%s %s = %s %s, want %s %s", c.wall, c.zone, Format(got), norm, c.want, c.norm)
		}
	}
	for _, bad := range [][2]string{
		{"", "UTC"}, {"2026-12-07", "UTC"}, {"2026-12-07T12:20:30", "UTC"}, {"tomorrow", "UTC"},
		{"2026-12-07T12:20", ""}, {"2026-12-07T12:20", "Local"}, {"2026-12-07T12:20", "Mars/Olympus"},
	} {
		if _, _, err := OnceAt(bad[0], bad[1]); err == nil {
			t.Errorf("%q %q: want an error", bad[0], bad[1])
		}
	}
}
