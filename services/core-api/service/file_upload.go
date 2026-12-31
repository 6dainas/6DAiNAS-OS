package service

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"sync"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/pkg/fileaccess"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

const (
	maxUploadChunks    = 1 << 20
	maxUploadChunkSize = 1 << 30
)

// ErrInvalidUpload is returned for chunk numbers or sizes that don't fit
// the upload.
var ErrInvalidUpload = errors.New("invalid upload chunk")

type FileInfo struct {
	init             bool
	uploaded         []bool
	uploadedChunkNum int64
}

type FileUploadService struct {
	uploadStatus sync.Map
	lock         sync.RWMutex
}

func NewFileUploadService() *FileUploadService {
	return &FileUploadService{
		uploadStatus: sync.Map{},
		lock:         sync.RWMutex{},
	}
}

func (s *FileUploadService) TestChunk(
	c echo.Context,
	identifier string,
	chunkNumber int64,
) error {
	fileInfoTemp, ok := s.uploadStatus.Load(identifier)

	if !ok {
		return fmt.Errorf("file not found")
	}

	fileInfo := fileInfoTemp.(*FileInfo)

	if !fileInfo.init {
		return fmt.Errorf("file not init")
	}

	if chunkNumber < 1 || chunkNumber > int64(len(fileInfo.uploaded)) {
		return ErrInvalidUpload
	}
	// return StatusNoContent instead of 404
	// the is require by frontend
	if !fileInfo.uploaded[chunkNumber-1] {
		return fmt.Errorf("file not found")
	}

	return nil
}

// uploadTarget checks that path is a data folder and that relativePath
// stays inside it (#16), and returns the file to write.
func uploadTarget(path, relativePath string) (string, error) {
	base, err := fileaccess.Path(path)
	if err != nil {
		return "", err
	}
	if relativePath == "" {
		return "", platform.ErrInvalidPath
	}
	target, err := fileaccess.Path(filepath.Join(base, relativePath))
	if err != nil {
		return "", err
	}
	if target == base {
		return "", platform.ErrInvalidPath
	}
	return target, nil
}

func (s *FileUploadService) UploadFile(
	c echo.Context,
	path string,
	chunkNumber int64,
	chunkSize int64,
	currentChunkSize int64,
	totalChunks int64,
	totalSize int64,
	identifier string,
	relativePath string,
	fileName string,
	bin *multipart.FileHeader,
) error {
	if totalChunks < 1 || totalChunks > maxUploadChunks || chunkNumber < 1 || chunkNumber > totalChunks ||
		chunkSize < 1 || chunkSize > maxUploadChunkSize {
		return ErrInvalidUpload
	}
	target, err := uploadTarget(path, relativePath)
	if err != nil {
		return err
	}
	tmpPath := target + ".tmp"

	s.lock.Lock()
	fileInfoTemp, ok := s.uploadStatus.Load(identifier)
	var fileInfo *FileInfo

	if relativePath != fileName {
		// uploaded file is folder
		folderPath := filepath.Dir(target)
		if _, err := os.Stat(folderPath); os.IsNotExist(err) {
			err := os.MkdirAll(folderPath, platform.SharedDirMode)
			if err != nil {
				s.lock.Unlock()
				return err
			}
		}
	}

	file, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		s.lock.Unlock()
		return err
	}
	defer file.Close()

	if !ok {
		// First chunk of this upload: drop whatever an earlier, longer
		// upload left in the temporary file.
		if err := file.Truncate(0); err != nil {
			s.lock.Unlock()
			return err
		}

		// file info init
		fileInfo = &FileInfo{
			init:             true,
			uploaded:         make([]bool, totalChunks),
			uploadedChunkNum: 0,
		}
		s.uploadStatus.Store(identifier, fileInfo)
	} else {
		fileInfo = fileInfoTemp.(*FileInfo)
		if int64(len(fileInfo.uploaded)) != totalChunks {
			s.lock.Unlock()
			return ErrInvalidUpload
		}
	}

	s.lock.Unlock()

	_, err = file.Seek((chunkNumber-1)*chunkSize, io.SeekStart)
	if err != nil {
		return err
	}

	src, err := bin.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	_, err = io.Copy(file, src)

	if err != nil {
		fmt.Println(err)
		return err
	}

	s.lock.Lock()
	// handle file after write a chunk
	// handle single chunk upload twice
	if !fileInfo.uploaded[chunkNumber-1] {
		fileInfo.uploadedChunkNum++
		fileInfo.uploaded[chunkNumber-1] = true
	}

	// handle file after write all chunk
	if fileInfo.uploadedChunkNum == totalChunks {
		err := file.Close()
		if err != nil {
			logger.Error("close file error: ", zap.Error(err))
		}

		err = os.Rename(tmpPath, target)
		if err != nil {
			logger.Error("rename file error: ", zap.Error(err))
		}
		// remove upload status info after upload complete
		s.uploadStatus.Delete(identifier)
	}
	s.lock.Unlock()

	return nil
}
