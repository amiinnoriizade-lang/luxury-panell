package httpapi

import (
	"testing"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
)

func TestAccountTrafficDeltaPreservesUnknownDirection(t *testing.T) {
	nextUp, nextDown, delta := accountTrafficDelta(100, 200, xray.UserTrafficTotal{
		UploadBytes: 140, UploadKnown: true,
	})
	if nextUp != 140 || nextDown != 200 || delta != 40 {
		t.Fatalf("got next=(%d,%d) delta=%d, want (140,200) and 40", nextUp, nextDown, delta)
	}
}

func TestAccountTrafficDeltaRebasesResetDirectionIndependently(t *testing.T) {
	nextUp, nextDown, delta := accountTrafficDelta(100, 200, xray.UserTrafficTotal{
		UploadBytes: 5, UploadKnown: true,
		DownloadBytes: 260, DownloadKnown: true,
	})
	if nextUp != 5 || nextDown != 260 || delta != 60 {
		t.Fatalf("got next=(%d,%d) delta=%d, want (5,260) and 60", nextUp, nextDown, delta)
	}
}

func TestAccountTrafficDeltaSaturatesOnOverflow(t *testing.T) {
	_, _, delta := accountTrafficDelta(0, 0, xray.UserTrafficTotal{
		UploadBytes: int64(^uint64(0) >> 1), UploadKnown: true,
		DownloadBytes: 1, DownloadKnown: true,
	})
	if delta != int64(^uint64(0) >> 1) {
		t.Fatalf("delta = %d, want saturated MaxInt64", delta)
	}
}

func TestAccountTrafficDeltaWithNoKnownCountersDoesNotChangeBaseline(t *testing.T) {
	nextUp, nextDown, delta := accountTrafficDelta(123, 456, xray.UserTrafficTotal{})
	if nextUp != 123 || nextDown != 456 || delta != 0 {
		t.Fatalf("got next=(%d,%d) delta=%d, want unchanged baseline and zero", nextUp, nextDown, delta)
	}
}
