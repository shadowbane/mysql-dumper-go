package destinations_test

import (
	"context"
	"testing"

	"app/services/destinations"
)

func TestLocalDestinationStorageCapacity(t *testing.T) {
	dir := t.TempDir()
	dest := destinations.NewLocalWithRoot("local", "nested/backups", dir, "")

	capInfo, err := dest.StorageCapacity(context.Background())
	if err != nil {
		t.Fatalf("StorageCapacity failed: %v", err)
	}
	if capInfo.TotalBytes <= 0 {
		t.Fatalf("expected TotalBytes > 0, got %d", capInfo.TotalBytes)
	}
	if capInfo.AvailableBytes <= 0 || capInfo.AvailableBytes > capInfo.TotalBytes {
		t.Fatalf("unexpected AvailableBytes %d (TotalBytes=%d)", capInfo.AvailableBytes, capInfo.TotalBytes)
	}
	if capInfo.UsedPercent < 0 || capInfo.UsedPercent > 100 {
		t.Fatalf("unexpected UsedPercent %d", capInfo.UsedPercent)
	}
	if capInfo.HumanTotal == "" || capInfo.HumanAvailable == "" || capInfo.HumanUsed == "" {
		t.Fatalf("expected populated human labels, got %+v", capInfo)
	}
}

func TestParseDFOutput(t *testing.T) {
	t.Run("standard single line df -Pk", func(t *testing.T) {
		out := `Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/sda1        104857600  41943040  62914560      40% /
`
		total, avail, err := destinations.ParseDFOutput(out)
		if err != nil {
			t.Fatalf("ParseDFOutput failed: %v", err)
		}
		if total != 104857600*1024 || avail != 62914560*1024 {
			t.Fatalf("got total=%d avail=%d", total, avail)
		}
	})

	t.Run("wrapped two-line device name and mount with spaces", func(t *testing.T) {
		out := `Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/mapper/vg_data-lv_backups
                  52428800  10485760  41943040      20% /mnt/Backup Drive
`
		total, avail, err := destinations.ParseDFOutput(out)
		if err != nil {
			t.Fatalf("ParseDFOutput failed: %v", err)
		}
		if total != 52428800*1024 || avail != 41943040*1024 {
			t.Fatalf("got total=%d avail=%d", total, avail)
		}
	})
}
