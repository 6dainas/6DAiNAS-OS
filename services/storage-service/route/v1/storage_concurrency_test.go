package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/model"
	"github.com/IceWhaleTech/CasaOS-Common/utils/common_err"
	"github.com/labstack/echo/v4"

	model1 "github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/service"
	model2 "github.com/IceWhaleTech/CasaOS-LocalStorage/service/model"
)

// fakeServices stands in for service.MyService. Only Disk() is implemented;
// calling anything else panics, which would show up as a test failure.
type fakeServices struct {
	service.Services
	disk *fakeDisk
}

func (f *fakeServices) Disk() service.DiskService { return f.disk }

// fakeDisk records how many formats ran and blocks inside FormatDisk until
// the test releases it, so concurrent requests overlap.
type fakeDisk struct {
	service.DiskService
	formatted   atomic.Bool
	formatCalls atomic.Int32
	release     chan struct{}
}

func (d *fakeDisk) GetDiskInfo(path string) model1.LSBLKModel {
	uuid := "uuid-before"
	if d.formatted.Load() {
		uuid = "uuid-after"
	}
	return model1.LSBLKModel{Name: "sdz1", Path: path, UUID: uuid}
}

func (d *fakeDisk) UmountPointAndRemoveDir(model1.LSBLKModel) error { return nil }

func (d *fakeDisk) FormatDisk(string) error {
	d.formatCalls.Add(1)
	<-d.release
	d.formatted.Store(true)
	return nil
}

func (d *fakeDisk) MountDisk(string, string) (string, error) { return "", nil }
func (d *fakeDisk) SaveMountPointToDB(model2.Volume) error   { return nil }
func (d *fakeDisk) RemoveLSBLKCache()                        {}

func callPutFormatStorage(t *testing.T, path string) model.Result {
	t.Helper()
	body := `{"path":"` + path + `","volume":"/media/test"}`
	req := httptest.NewRequest(http.MethodPut, "/v1/storage", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	if err := PutFormatStorage(echo.New().NewContext(req, rec)); err != nil {
		t.Errorf("PutFormatStorage returned error: %v", err)
	}
	var res model.Result
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Errorf("decode response %q: %v", rec.Body.String(), err)
	}
	return res
}

// Regression test for #31: concurrent format requests for one disk must run
// the format once and reject the rest as busy.
func TestPutFormatStorageRejectsConcurrentFormatOfSameDisk(t *testing.T) {
	disk := &fakeDisk{release: make(chan struct{})}
	old := service.MyService
	service.MyService = &fakeServices{disk: disk}
	t.Cleanup(func() { service.MyService = old })

	const requests = 16
	var (
		start sync.WaitGroup
		done  sync.WaitGroup
		busy  atomic.Int32
		other atomic.Int32
	)
	start.Add(1)
	for i := 0; i < requests; i++ {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			switch res := callPutFormatStorage(t, "/dev/sdz1"); res.Success {
			case common_err.DISK_BUSYING:
				busy.Add(1)
			default:
				other.Add(1)
			}
		}()
	}
	start.Done()

	// Wait until every request but the one formatting has been turned
	// away, or give up after a while so a broken lock still lets the test
	// finish and report.
	deadline := time.Now().Add(5 * time.Second)
	for busy.Load() < requests-1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	close(disk.release)
	done.Wait()

	if got := disk.formatCalls.Load(); got != 1 {
		t.Errorf("FormatDisk ran %d times for one disk, want 1", got)
	}
	if busy.Load() != requests-1 || other.Load() != 1 {
		t.Errorf("got %d busy and %d other responses, want %d busy and 1 success", busy.Load(), other.Load(), requests-1)
	}

	// Once the first format finished the disk is free again.
	disk.formatted.Store(false)
	disk.release = make(chan struct{})
	close(disk.release)
	if res := callPutFormatStorage(t, "/dev/sdz1"); res.Success != common_err.SUCCESS {
		t.Errorf("format after the lock was released got code %d, want success", res.Success)
	}
}
