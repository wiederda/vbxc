package stdlib

import "testing"

func TestAPIIPMatch(t *testing.T) {
	cases := []struct {
		ip, pattern string
		want        bool
		wantErr     bool
	}{
		{"127.0.0.1", "127.0.0.1", true, false},
		{"127.0.0.2", "127.0.0.1", false, false},
		{"::1", "::1", true, false},
		{"::2", "::1", false, false},
		{"192.168.178.42", "192.168.178.0/24", true, false},
		{"192.168.179.42", "192.168.178.0/24", false, false},
		{"2001:db8::1", "2001:db8::/32", true, false},
		{"2001:db9::1", "2001:db8::/32", false, false},
		{"::ffff:192.168.1.2", "192.168.1.0/24", true, false},
		{"keine-ip", "127.0.0.1", false, true},
		{"127.0.0.1", "kein-netz", false, true},
		{"127.0.0.1", "127.0.0.0/33", false, true},
	}
	for _, c := range cases {
		got, err := apiIPMatch(c.ip, c.pattern)
		if (err != nil) != c.wantErr {
			t.Errorf("apiIPMatch(%q, %q): err=%v, erwartet Fehler=%v", c.ip, c.pattern, err, c.wantErr)
			continue
		}
		if err == nil && got != c.want {
			t.Errorf("apiIPMatch(%q, %q) = %v, erwartet %v", c.ip, c.pattern, got, c.want)
		}
	}
}
