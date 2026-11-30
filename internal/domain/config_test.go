package domain

import "testing"

func TestSyncMaxInflatedBytes(t *testing.T) {
	tests := []struct {
		name   string
		bodyMB int
		want   int64
	}{
		{name: "four times the body limit", bodyMB: 64, want: 4 * 64 << 20},
		{name: "unlimited when the body limit is zero", bodyMB: 0, want: 0},
		{name: "unlimited when the body limit is negative", bodyMB: -1, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Config{SyncMaxBodySizeMB: tt.bodyMB}

			if got := c.SyncMaxInflatedBytes(); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
