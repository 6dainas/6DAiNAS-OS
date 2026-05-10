package service

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/iampmpksamy/6dainas-os/services/app-management/common"
	"github.com/iampmpksamy/6dainas-os/services/app-management/pkg/docker"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/filters"
	client2 "github.com/docker/docker/client"
	"github.com/docker/docker/pkg/jsonmessage"
	"go.uber.org/zap"
)

// 检查镜像是否存在
func (ds *dockerService) IsExistImage(imageName string) bool {
	cli, err := client2.NewClientWithOpts(client2.FromEnv, client2.WithAPIVersionNegotiation())
	if err != nil {
		return false
	}
	defer cli.Close()
	filter := filters.NewArgs()
	filter.Add("reference", imageName)

	list, err := cli.ImageList(context.Background(), types.ImageListOptions{Filters: filter})

	if err == nil && len(list) > 0 {
		return true
	}

	return false
}

// 安装镜像
func (ds *dockerService) PullImage(ctx context.Context, imageName string) error {
	go PublishEventWrapper(ctx, common.EventTypeImagePullBegin, map[string]string{
		common.PropertyTypeImageName.Name: imageName,
	})

	defer PublishEventWrapper(ctx, common.EventTypeImagePullEnd, map[string]string{
		common.PropertyTypeImageName.Name: imageName,
	})

	if err := docker.PullImage(ctx, imageName, func(out io.ReadCloser) {
		pullImageProgress(ctx, out, "INSTALL", 1, 1)
	}); err != nil {
		go PublishEventWrapper(ctx, common.EventTypeImagePullError, map[string]string{
			common.PropertyTypeImageName.Name: imageName,
			common.PropertyTypeMessage.Name:   err.Error(),
		})
	}

	return nil
}

// Try to pull latest image.
//
// It returns `true` if the image is updated.
func (ds *dockerService) PullLatestImage(ctx context.Context, imageName string) (bool, error) {
	isImageUpdated := false

	go PublishEventWrapper(ctx, common.EventTypeImagePullBegin, map[string]string{
		common.PropertyTypeImageName.Name: imageName,
	})

	defer PublishEventWrapper(ctx, common.EventTypeImagePullEnd, map[string]string{
		common.PropertyTypeImageName.Name: imageName,

		// update image update information in the defer func below, instead of here.
		// this because PublishEventWrapper will retrieve the information from context and include all properties in the event.
		//
		// common.PropertyTypeImageUpdated.Name: fmt.Sprint(isImageUpdated),  // <- no need to do it here.
	})

	defer func() {
		// write image updated information as a property back to context, so both current func and external caller can see it
		properties := common.PropertiesFromContext(ctx)
		properties[common.PropertyTypeImageUpdated.Name] = fmt.Sprint(isImageUpdated) // <- instead, do it here.
	}()

	if strings.HasPrefix(imageName, "sha256:") {
		message := "container uses a pinned image, and cannot be updated"
		go PublishEventWrapper(ctx, common.EventTypeImagePullError, map[string]string{
			common.PropertyTypeImageName.Name: imageName,
			common.PropertyTypeMessage.Name:   message,
		})

		return false, fmt.Errorf(message)
	}

	imageInfo1, err := docker.Image(ctx, imageName)
	if err != nil {
		go PublishEventWrapper(ctx, common.EventTypeImagePullError, map[string]string{
			common.PropertyTypeImageName.Name: imageName,
			common.PropertyTypeMessage.Name:   err.Error(),
		})
		return false, err
	}

	if match, err := docker.CompareDigest(imageName, imageInfo1.RepoDigests); err != nil {
		// do nothing
	} else if match {
		return false, nil
	}

	if err = docker.PullImage(ctx, imageName, func(out io.ReadCloser) {
		pullImageProgress(ctx, out, "UPDATE", 1, 1)
	}); err != nil {
		go PublishEventWrapper(ctx, common.EventTypeImagePullError, map[string]string{
			common.PropertyTypeImageName.Name: imageName,
			common.PropertyTypeMessage.Name:   err.Error(),
		})
		return false, err
	}

	imageInfo2, err := docker.Image(ctx, imageName)
	if err != nil {
		go PublishEventWrapper(ctx, common.EventTypeImagePullError, map[string]string{
			common.PropertyTypeImageName.Name: imageName,
			common.PropertyTypeMessage.Name:   err.Error(),
		})
		return false, err
	}

	isImageUpdated = imageInfo1.ID != imageInfo2.ID
	return isImageUpdated, nil
}

// 删除镜像
func (ds *dockerService) RemoveImage(name string) error {
	cli, err := client2.NewClientWithOpts(client2.FromEnv, client2.WithAPIVersionNegotiation())
	if err != nil {
		return err
	}
	defer cli.Close()
	imageList, err := cli.ImageList(context.Background(), types.ImageListOptions{})
	if err != nil {
		return err
	}

	imageID := ""

Loop:
	for _, ig := range imageList {
		for _, i := range ig.RepoTags {
			if i == name {
				imageID = ig.ID
				break Loop
			}
		}
	}
	_, err = cli.ImageRemove(context.Background(), imageID, types.ImageRemoveOptions{})
	return err
}

type StatusType string

const (
	Pull         StatusType = "Pulling fs layer"
	PullComplete StatusType = "Pull complete"
)

type ProgressDetail struct {
	Current int64 `json:"current"`
	Total   int64 `json:"total"`
}

type PullOut struct {
	Status         StatusType     `json:"status"`
	ProgressDetail ProgressDetail `json:"progressDetail"`
	Id             string         `json:"id"`
}

type Throttler struct {
	InvokeInterval time.Duration
	LastInvokeTime time.Time
}

func NewThrottler(interval time.Duration) *Throttler {
	return &Throttler{
		InvokeInterval: interval,
	}
}

func (t *Throttler) ThrottleFunc(f func()) {
	if time.Since(t.LastInvokeTime) >= t.InvokeInterval {
		f()
		t.LastInvokeTime = time.Now()
	}
}

func pullImageProgress(ctx context.Context, out io.ReadCloser, notificationType string, totalImageNum int, currentImage int) {
	layerNum := 0
	completedLayerNum := 0
	alreadyExistsCount := 0 // layers that were already cached (no download needed)

	decoder := json.NewDecoder(out)
	if decoder == nil {
		logger.Error("failed to create json decoder")
		return
	}

	throttler := NewThrottler(500 * time.Millisecond)

	emitProgress := func(pct int) {
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		go PublishEventWrapper(ctx, common.EventTypeAppInstallProgress, map[string]string{
			common.PropertyTypeAppProgress.Name: fmt.Sprintf("%d", pct),
		})
	}

	for decoder.More() {
		var message jsonmessage.JSONMessage
		if err := decoder.Decode(&message); err != nil {
			logger.Error("failed to decode json message", zap.Error(err))
			continue
		}

		switch message.Status {
		case string(Pull):
			// A new layer is being fetched.
			layerNum++

		case string(PullComplete):
			// A layer download+extraction finished.
			completedLayerNum++

		case "Already exists":
			// Layer was in the local cache — treat as instantly complete.
			layerNum++
			completedLayerNum++
			alreadyExistsCount++

		default:
			// "Status: Image is up to date for X" or "Status: Downloaded newer image for X"
			// These are final-status lines; the pull is 100% done.
			if strings.HasPrefix(message.Status, "Status: Image is up to date for ") ||
				strings.HasPrefix(message.Status, "Status: Downloaded newer image for ") {
				emitProgress(100)
				return
			}
		}

		// Calculate fractional progress.
		// Guard against layerNum == 0 (no "Pulling fs layer" events yet) to
		// avoid a divide-by-zero that produced NaN → progress stuck at 0.
		var completedFraction float32
		if layerNum > 0 {
			completedFraction = float32(completedLayerNum) / float32(layerNum)
		} else if alreadyExistsCount > 0 {
			// All layers were cached — image is effectively 100% "downloaded".
			completedFraction = 1.0
		} else {
			// No layer events yet; show a small non-zero value so the UI
			// indicates activity rather than appearing stuck at 0%.
			completedFraction = 0.0
		}

		// Weight this image's contribution by its position in the pull sequence.
		prevImagesFraction := float32(currentImage-1) / float32(totalImageNum)
		currentImageFraction := float32(currentImage) / float32(totalImageNum)
		progress := (prevImagesFraction + completedFraction*(currentImageFraction-prevImagesFraction)) * 100

		throttler.ThrottleFunc(func() {
			emitProgress(int(progress))
		})
	}

	// Stream ended — ensure we reach 100% for this image slot.
	emitProgress(int(float32(currentImage) / float32(totalImageNum) * 100))
}
