package model

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unsafe"

	gnet "github.com/shirou/gopsutil/v3/net"
)

func TestIOCountersStatTypesDifferInSize(t *testing.T) {
	src, dst := unsafe.Sizeof(gnet.IOCountersStat{}), unsafe.Sizeof(IOCountersStat{})
	if src >= dst {
		t.Skipf("gopsutil struct (%d bytes) is no longer smaller than the model (%d bytes)", src, dst)
	}
	t.Logf("gopsutil IOCountersStat = %d bytes, model IOCountersStat = %d bytes: a pointer cast reads %d bytes past the source", src, dst, dst-src)
}

func TestNewIOCountersStatCopiesEveryField(t *testing.T) {
	src := gnet.IOCountersStat{Name: "eth0", BytesSent: 1, BytesRecv: 2, PacketsSent: 3, PacketsRecv: 4,
		Errin: 5, Errout: 6, Dropin: 7, Dropout: 8, Fifoin: 9, Fifoout: 10}

	got := NewIOCountersStat(src, "up", 1793555000)

	sv, gv := reflect.ValueOf(src), reflect.ValueOf(got)
	for i := 0; i < sv.NumField(); i++ {
		name := sv.Type().Field(i).Name
		f := gv.FieldByName(name)
		if !f.IsValid() {
			t.Errorf("model has no field %s: add it to IOCountersStat and NewIOCountersStat", name)
			continue
		}
		if !reflect.DeepEqual(f.Interface(), sv.Field(i).Interface()) {
			t.Errorf("field %s = %v, want %v", name, f.Interface(), sv.Field(i).Interface())
		}
	}
	if got.State != "up" || got.Time != 1793555000 {
		t.Fatalf("State/Time not set: %+v", got)
	}
}

// TestNoUnsafeCastsToIOCountersStat guards against the pattern returning.
func TestNoUnsafeCastsToIOCountersStat(t *testing.T) {
	err := filepath.Walk("..", func(path string, info os.FileInfo, err error) error {
		// other packages' tests run at the same time and remove their temporary folders
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "IOCountersStat)(unsafe.Pointer") {
			t.Errorf("%s converts to IOCountersStat with unsafe.Pointer; use NewIOCountersStat", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
