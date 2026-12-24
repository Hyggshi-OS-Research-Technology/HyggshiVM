package core

import (
	"strings"
	"testing"
	"time"
)

func TestCheckResources(t *testing.T) {
	if checkResources(2048, 1) != nil {
		t.Fatal("cấu hình hợp lệ bị từ chối")
	}
	if checkResources(100, 1) == nil || checkResources(2048, 0) == nil {
		t.Fatal("cấu hình sai được chấp nhận")
	}
}

func TestSnapshotXML(t *testing.T) {
	x, err := snapshotXML("", "a<b", time.Date(2026, 1, 2, 3, 4, 5, 6e6, time.UTC))
	if err != nil || !strings.Contains(x, "20260102-030405-006") || !strings.Contains(x, "a&lt;b") {
		t.Fatal(x, err)
	}
}
