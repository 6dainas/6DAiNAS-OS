package v1

// Opening and saving text files from the Files page of UI 2.0 (#219).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"unicode/utf8"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/labstack/echo/v4"
)

// fileManagerTextLimit is the largest text file the editor opens or saves.
const fileManagerTextLimit = 2 << 20

var (
	errTextTooLarge = errors.New("this file is larger than 2 MB, which is too large to open as text")
	errNotText      = errors.New("this file is not plain text")
)

type fileManagerContent struct {
	Content string `json:"content"`
	// Version identifies the content. A save must name the version it
	// started from, so it can't undo a change made elsewhere meanwhile.
	Version string `json:"version"`
}

type fileManagerContentRequest struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Version string `json:"version"`
}

func textVersion(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readFileManagerText returns the file's text, or an error and the HTTP
// status for it.
func readFileManagerText(virtual string) (absolute string, data []byte, status int, err error) {
	absolute, err = resolveFileManagerPath(virtual, true)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil, http.StatusNotFound, errors.New("this file is no longer there")
		}
		return "", nil, http.StatusBadRequest, err
	}
	// Checked before opening: opening a pipe would wait forever.
	info, err := os.Lstat(absolute)
	if err != nil {
		return "", nil, http.StatusInternalServerError, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, http.StatusBadRequest, errors.New("only files can be opened")
	}
	input, err := os.Open(absolute)
	if err != nil {
		return "", nil, http.StatusInternalServerError, err
	}
	defer input.Close()
	data, err = io.ReadAll(io.LimitReader(input, fileManagerTextLimit+1))
	if err != nil {
		return "", nil, http.StatusInternalServerError, err
	}
	if len(data) > fileManagerTextLimit {
		return "", nil, http.StatusRequestEntityTooLarge, errTextTooLarge
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", nil, http.StatusUnsupportedMediaType, errNotText
	}
	return absolute, data, http.StatusOK, nil
}

// GetFileManagerContent returns a text file as JSON, so a browser never
// treats it as a page.
func GetFileManagerContent(ctx echo.Context) error {
	_, data, status, err := readFileManagerText(ctx.QueryParam("path"))
	if err != nil {
		return fileManagerError(ctx, status, err)
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: fileManagerContent{Content: string(data), Version: textVersion(data)}})
}

// PutFileManagerContent saves an existing text file.
func PutFileManagerContent(ctx echo.Context) error {
	request := fileManagerContentRequest{}
	if err := ctx.Bind(&request); err != nil || request.Version == "" {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("invalid save request"))
	}
	if len(request.Content) > fileManagerTextLimit {
		return fileManagerError(ctx, http.StatusRequestEntityTooLarge, errTextTooLarge)
	}
	absolute, current, status, err := readFileManagerText(request.Path)
	if err != nil {
		return fileManagerError(ctx, status, err)
	}
	if textVersion(current) != request.Version {
		return fileManagerError(ctx, http.StatusConflict, errors.New("this file was changed somewhere else after you opened it"))
	}
	content := []byte(request.Content)
	if bytes.IndexByte(content, 0) >= 0 {
		return fileManagerError(ctx, http.StatusUnsupportedMediaType, errNotText)
	}
	// Keeps the owner and permissions, and the old text if the write fails.
	if err := platform.WriteFileAtomic(absolute, content, 0o644); err != nil {
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: map[string]string{"version": textVersion(content)}})
}
