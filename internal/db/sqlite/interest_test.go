package sqlite

import "testing"

func TestBucketListens(t *testing.T) {
	type bucket struct {
		start, end, count int64
	}
	tests := []struct {
		name       string
		timestamps []int64
		count      int
		now        int64
		want       []bucket
	}{
		{
			name:       "counts match exclusive boundaries when duration is uneven",
			timestamps: []int64{100, 103, 104, 106, 110, 112},
			count:      4,
			now:        112,
			want:       []bucket{{100, 104, 2}, {104, 107, 2}, {107, 110, 0}, {110, 113, 2}},
		},
		{
			name:       "short history includes the latest listen",
			timestamps: []int64{100, 100, 101},
			count:      16,
			now:        99,
			want:       []bucket{{100, 101, 2}, {101, 102, 1}},
		},
		{
			name:  "empty history",
			count: 2,
			now:   100,
			want:  []bucket{{100, 100, 0}, {100, 100, 0}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buckets := bucketListens(tt.timestamps, tt.count, tt.now)
			if len(buckets) != len(tt.want) {
				t.Fatalf("got %d buckets, want %d", len(buckets), len(tt.want))
			}
			for i, b := range buckets {
				got := bucket{b.BucketStart.Unix(), b.BucketEnd.Unix(), b.ListenCount}
				if got != tt.want[i] {
					t.Errorf("bucket %d = %+v, want %+v", i, got, tt.want[i])
				}
			}
		})
	}
}
