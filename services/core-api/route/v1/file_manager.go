package v1

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/samba"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

const (
	fileManagerVirtualRoot  = "/DATA"
	fileManagerDeletePhrase = "DELETE PERMANENTLY"
	fileManagerUploadLimit  = int64(32 << 30)
)

type fileManagerEntry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	IsDir    bool      `json:"is_dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Shared   bool      `json:"shared"`
	ShareID  uint      `json:"share_id,omitempty"`
}

type fileManagerList struct {
	Content []fileManagerEntry `json:"content"`
	Total   int                `json:"total"`
}

type fileManagerCreateRequest struct {
	Parent string `json:"parent"`
	Name   string `json:"name"`
}

type fileManagerRenameRequest struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type fileManagerOperateRequest struct {
	Type        string   `json:"type"`
	Paths       []string `json:"paths"`
	Destination string   `json:"destination"`
}

type fileManagerDeleteRequest struct {
	Paths        []string `json:"paths"`
	Confirmation string   `json:"confirmation"`
}

func fileManagerRoot() string {
	if root := os.Getenv("SIXDAINAS_FILE_MANAGER_ROOT"); root != "" {
		return root
	}
	return fileManagerVirtualRoot
}

func validateFileManagerName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") || len(name) > 255 {
		return "", errors.New("name must be visible and between 1 and 255 characters")
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return "", errors.New("name must not contain path separators")
	}
	for _, character := range name {
		if character < 0x20 || character == 0x7f {
			return "", errors.New("name must not contain control characters")
		}
	}
	return name, nil
}

func virtualPathSegments(value string) ([]string, error) {
	if value == "" {
		value = fileManagerVirtualRoot
	}
	if strings.ContainsAny(value, "\\\x00") {
		return nil, errors.New("invalid file path")
	}
	trimmed := strings.TrimSuffix(value, "/")
	if trimmed == "" {
		trimmed = "/"
	}
	parts := strings.Split(strings.TrimPrefix(trimmed, "/"), "/")
	if len(parts) == 0 || parts[0] != strings.TrimPrefix(fileManagerVirtualRoot, "/") {
		return nil, errors.New("file path is outside /DATA")
	}
	for _, part := range parts[1:] {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".") {
			return nil, errors.New("hidden and traversal path segments are not allowed")
		}
	}
	return parts[1:], nil
}

// Shared folders of other computers are mounted at /mnt/<host>/<share> and
// keep that path in File Manager (#220).

// mountedRemoteShares returns the shares of a saved connection that are
// mounted now. ok is false when host is not a saved connection, so nothing
// else under /mnt is ever reachable. A variable so that tests can replace it.
var mountedRemoteShares = func(host string) (shares []string, ok bool) {
	connections := service.MyService.Connections()
	if len(connections.GetConnectionByHost(host)) == 0 {
		return nil, false
	}
	return connections.MountedShares(host), true
}

var fileManagerRemoteRoot = samba.MountRoot

// remotePathSegments splits /mnt/<host>/<share>/... into its segments after
// /mnt. ok is false when value is not below /mnt.
func remotePathSegments(value string) (segments []string, ok bool, err error) {
	rest, ok := strings.CutPrefix(value, samba.MountRoot+"/")
	if !ok {
		return nil, false, nil
	}
	segments, err = virtualPathSegments(fileManagerVirtualRoot + "/" + rest)
	if err == nil && len(segments) == 0 {
		err = errors.New("invalid file path")
	}
	return segments, true, err
}

// resolveRemotePath resolves a path inside a mounted share. The folder of the
// computer itself is refused: it is on this NAS, so anything written there, or
// in the folder of a share that is not mounted, would fill the system disk.
func resolveRemotePath(segments []string, mustExist bool) (string, error) {
	shares, ok := mountedRemoteShares(segments[0])
	if !ok {
		return "", errors.New("this NAS is not connected to that computer")
	}
	if len(segments) < 2 {
		return "", errors.New("open one of the shared folders first")
	}
	if !slices.Contains(shares, segments[1]) {
		return "", errors.New("this shared folder is not connected")
	}
	return walkFileManagerPath(filepath.Join(fileManagerRemoteRoot, segments[0], segments[1]), segments[2:], mustExist)
}

// isRemoteShareRoot reports whether absolute is a whole share of another
// computer. Deleting or moving that would empty it on the other computer.
func isRemoteShareRoot(absolute string) bool {
	return filepath.Dir(filepath.Dir(absolute)) == fileManagerRemoteRoot
}

var errRemoteShareRoot = errors.New("a whole shared folder of another computer cannot be renamed, moved or deleted: remove the connection instead")

// remoteHostEntries lists the mounted shares of a computer without touching
// them, so that it also answers while that computer is off.
func remoteHostEntries(host string) ([]fileManagerEntry, error) {
	shares, ok := mountedRemoteShares(host)
	if !ok {
		return nil, errors.New("this NAS is not connected to that computer")
	}
	entries := make([]fileManagerEntry, 0, len(shares))
	for _, share := range shares {
		entries = append(entries, fileManagerEntry{Name: share, Path: samba.MountRoot + "/" + host + "/" + share, IsDir: true})
	}
	return entries, nil
}

func resolveFileManagerPath(value string, mustExist bool) (string, error) {
	if segments, remote, err := remotePathSegments(value); err != nil {
		return "", err
	} else if remote {
		return resolveRemotePath(segments, mustExist)
	}
	segments, err := virtualPathSegments(value)
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(fileManagerRoot())
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("file manager root is unavailable: %w", err)
	}
	return walkFileManagerPath(root, segments, mustExist)
}

func walkFileManagerPath(root string, segments []string, mustExist bool) (string, error) {
	target := root
	for index, segment := range segments {
		target = filepath.Join(target, segment)
		info, statErr := os.Lstat(target)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) && !mustExist && index == len(segments)-1 {
				return target, nil
			}
			return "", statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symbolic links are not supported by File Manager")
		}
	}
	return target, nil
}

func virtualFileManagerPath(absolute string) (string, error) {
	root, err := filepath.Abs(fileManagerRoot())
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, absolute)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		if remote, found := strings.CutPrefix(absolute, fileManagerRemoteRoot+"/"); found {
			return samba.MountRoot + "/" + remote, nil
		}
		return "", errors.New("path is outside File Manager root")
	}
	if relative == "." {
		return fileManagerVirtualRoot, nil
	}
	return fileManagerVirtualRoot + "/" + filepath.ToSlash(relative), nil
}

// The folders 6DAiNAS creates at the top of DATA. Apps keep their settings in AppData, and the
// rest are where shares and apps expect to find media and downloads, so none of them can be
// deleted, renamed or moved away from Files. Their contents can.
var fileManagerSystemFolders = map[string]struct{}{
	"AppData": {}, "Documents": {}, "Downloads": {}, "Gallery": {}, "Media": {},
}

func isFileManagerSystemFolder(absolute, root string) bool {
	if filepath.Dir(absolute) != root {
		return false
	}
	_, protected := fileManagerSystemFolders[filepath.Base(absolute)]
	return protected
}

func fileManagerSystemFolderError(ctx echo.Context, absolute string) error {
	return fileManagerError(ctx, http.StatusForbidden, fmt.Errorf("%s is a system folder and cannot be deleted, renamed or moved", filepath.Base(absolute)))
}

func fileManagerError(ctx echo.Context, status int, err error) error {
	return ctx.JSON(status, model.Result{Success: status, Message: err.Error()})
}

func hasFileManagerShareWithin(absolute string) bool {
	clean := filepath.Clean(absolute)
	for _, share := range service.MyService.Shares().GetSharesList() {
		sharePath := filepath.Clean(share.Path)
		if sharePath == clean || strings.HasPrefix(sharePath, clean+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func GetFileManagerList(ctx echo.Context) error {
	if segments, remote, err := remotePathSegments(ctx.QueryParam("path")); remote && err == nil && len(segments) == 1 {
		content, err := remoteHostEntries(segments[0])
		if err != nil {
			return fileManagerError(ctx, http.StatusBadRequest, err)
		}
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: fileManagerList{Content: content, Total: len(content)}})
	}
	absolute, err := resolveFileManagerPath(ctx.QueryParam("path"), true)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	root, _ := resolveFileManagerPath(fileManagerVirtualRoot, true)
	if absolute != root {
		info, statErr := os.Stat(absolute)
		if statErr != nil || !info.IsDir() {
			return fileManagerError(ctx, http.StatusBadRequest, errors.New("requested path is not a directory"))
		}
	}
	items, err := os.ReadDir(absolute)
	if err != nil {
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	shares := service.MyService.Shares().GetSharesList()
	shareByPath := make(map[string]uint, len(shares))
	for _, share := range shares {
		shareByPath[filepath.Clean(share.Path)] = share.ID
	}
	content := make([]fileManagerEntry, 0, len(items))
	for _, item := range items {
		if strings.HasPrefix(item.Name(), ".") || item.Type()&os.ModeSymlink != 0 {
			continue
		}
		itemPath := filepath.Join(absolute, item.Name())
		info, infoErr := os.Lstat(itemPath)
		if infoErr != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		virtual, pathErr := virtualFileManagerPath(itemPath)
		if pathErr != nil {
			continue
		}
		shareID, shared := shareByPath[filepath.Clean(itemPath)]
		content = append(content, fileManagerEntry{
			Name: item.Name(), Path: virtual, IsDir: info.IsDir(), Size: info.Size(),
			Modified: info.ModTime(), Shared: shared, ShareID: shareID,
		})
	}
	sort.SliceStable(content, func(i, j int) bool {
		if content[i].IsDir != content[j].IsDir {
			return content[i].IsDir
		}
		return strings.ToLower(content[i].Name) < strings.ToLower(content[j].Name)
	})
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: fileManagerList{Content: content, Total: len(content)}})
}

func PostFileManagerFolder(ctx echo.Context) error {
	request := fileManagerCreateRequest{}
	if err := ctx.Bind(&request); err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("invalid folder request"))
	}
	name, err := validateFileManagerName(request.Name)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	parent, err := resolveFileManagerPath(request.Parent, true)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	parentInfo, err := os.Stat(parent)
	if err != nil || !parentInfo.IsDir() {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("parent is not a directory"))
	}
	destinationVirtual := strings.TrimSuffix(request.Parent, "/") + "/" + name
	destination, err := resolveFileManagerPath(destinationVirtual, false)
	if err != nil {
		return fileManagerError(ctx, http.StatusConflict, errors.New("folder already exists"))
	}
	if err := os.Mkdir(destination, 0o755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fileManagerError(ctx, http.StatusConflict, errors.New("folder already exists"))
		}
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	return ctx.JSON(http.StatusCreated, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

func PutFileManagerName(ctx echo.Context) error {
	request := fileManagerRenameRequest{}
	if err := ctx.Bind(&request); err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("invalid rename request"))
	}
	name, err := validateFileManagerName(request.Name)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	source, err := resolveFileManagerPath(request.Path, true)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	root, _ := resolveFileManagerPath(fileManagerVirtualRoot, true)
	if source == root {
		return fileManagerError(ctx, http.StatusForbidden, errors.New("the File Manager root cannot be renamed"))
	}
	if isFileManagerSystemFolder(source, root) {
		return fileManagerSystemFolderError(ctx, source)
	}
	if isRemoteShareRoot(source) {
		return fileManagerError(ctx, http.StatusForbidden, errRemoteShareRoot)
	}
	if hasFileManagerShareWithin(source) {
		return fileManagerError(ctx, http.StatusConflict, errors.New("remove the SMB share before renaming this item"))
	}
	destinationVirtual := strings.TrimSuffix(request.Path, "/")
	destinationVirtual = destinationVirtual[:strings.LastIndex(destinationVirtual, "/")] + "/" + name
	destination, err := resolveFileManagerPath(destinationVirtual, false)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	if _, statErr := os.Lstat(destination); !errors.Is(statErr, os.ErrNotExist) {
		return fileManagerError(ctx, http.StatusConflict, errors.New("destination already exists"))
	}
	if err := ensureNoSymlinks(source); err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	if err := os.Rename(source, destination); err != nil {
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

func ensureNoSymlinks(source string) error {
	return filepath.WalkDir(source, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("items containing symbolic links cannot be copied or moved")
		}
		return nil
	})
}

func copyFileManagerTree(source, destination string) error {
	return filepath.WalkDir(source, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("symbolic links are not supported")
		}
		relative, err := filepath.Rel(source, current)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.Mkdir(target, info.Mode().Perm())
		}
		input, err := os.Open(current)
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		inputCloseErr := input.Close()
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputCloseErr != nil {
			return inputCloseErr
		}
		return closeErr
	})
}

func PostFileManagerOperate(ctx echo.Context) error {
	request := fileManagerOperateRequest{}
	if err := ctx.Bind(&request); err != nil || (request.Type != "copy" && request.Type != "move") || len(request.Paths) == 0 || len(request.Paths) > 100 {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("invalid copy or move request"))
	}
	destination, err := resolveFileManagerPath(request.Destination, true)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	destinationInfo, err := os.Stat(destination)
	if err != nil || !destinationInfo.IsDir() {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("destination is not a directory"))
	}
	root, _ := resolveFileManagerPath(fileManagerVirtualRoot, true)
	type resolvedOperation struct {
		source string
		final  string
	}
	operations := make([]resolvedOperation, 0, len(request.Paths))
	seenSource := make(map[string]struct{}, len(request.Paths))
	seenFinal := make(map[string]struct{}, len(request.Paths))
	for _, virtual := range request.Paths {
		source, resolveErr := resolveFileManagerPath(virtual, true)
		if resolveErr != nil || source == root {
			return fileManagerError(ctx, http.StatusBadRequest, errors.New("invalid source path"))
		}
		if _, duplicate := seenSource[source]; duplicate {
			return fileManagerError(ctx, http.StatusBadRequest, errors.New("duplicate source path"))
		}
		seenSource[source] = struct{}{}
		if request.Type == "move" && isFileManagerSystemFolder(source, root) {
			return fileManagerSystemFolderError(ctx, source)
		}
		if request.Type == "move" && isRemoteShareRoot(source) {
			return fileManagerError(ctx, http.StatusForbidden, errRemoteShareRoot)
		}
		if request.Type == "move" && hasFileManagerShareWithin(source) {
			return fileManagerError(ctx, http.StatusConflict, errors.New("remove SMB shares before moving shared items"))
		}
		if destination == source || strings.HasPrefix(destination, source+string(filepath.Separator)) {
			return fileManagerError(ctx, http.StatusBadRequest, errors.New("an item cannot be copied or moved inside itself"))
		}
		if err := ensureNoSymlinks(source); err != nil {
			return fileManagerError(ctx, http.StatusBadRequest, err)
		}
		final := filepath.Join(destination, filepath.Base(source))
		if _, duplicate := seenFinal[final]; duplicate {
			return fileManagerError(ctx, http.StatusConflict, errors.New("selected items have conflicting destination names"))
		}
		seenFinal[final] = struct{}{}
		if _, err := os.Lstat(final); !errors.Is(err, os.ErrNotExist) {
			return fileManagerError(ctx, http.StatusConflict, fmt.Errorf("%s already exists in the destination", filepath.Base(source)))
		}
		operations = append(operations, resolvedOperation{source: source, final: final})
	}
	for index, operation := range operations {
		for otherIndex, other := range operations {
			if index != otherIndex && strings.HasPrefix(other.source, operation.source+string(filepath.Separator)) {
				return fileManagerError(ctx, http.StatusBadRequest, errors.New("a batch cannot contain both a folder and its descendant"))
			}
		}
	}
	for _, operation := range operations {
		source := operation.source
		final := operation.final
		if request.Type == "move" {
			if err := os.Rename(source, final); err == nil {
				continue
			}
		}
		temporary := filepath.Join(destination, ".6dainas-copy-"+uuid.NewString())
		if err := copyFileManagerTree(source, temporary); err != nil {
			_ = os.RemoveAll(temporary)
			return fileManagerError(ctx, http.StatusInternalServerError, err)
		}
		if err := os.Rename(temporary, final); err != nil {
			_ = os.RemoveAll(temporary)
			return fileManagerError(ctx, http.StatusInternalServerError, err)
		}
		if request.Type == "move" {
			if err := os.RemoveAll(source); err != nil {
				return fileManagerError(ctx, http.StatusInternalServerError, errors.New("copy completed but source removal failed"))
			}
		}
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

func PostFileManagerPermanentDelete(ctx echo.Context) error {
	request := fileManagerDeleteRequest{}
	if err := ctx.Bind(&request); err != nil || request.Confirmation != fileManagerDeletePhrase || len(request.Paths) == 0 || len(request.Paths) > 100 {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("permanent deletion requires the exact confirmation phrase"))
	}
	root, _ := resolveFileManagerPath(fileManagerVirtualRoot, true)
	resolved := make([]string, 0, len(request.Paths))
	for _, virtual := range request.Paths {
		absolute, err := resolveFileManagerPath(virtual, true)
		if err != nil || absolute == root {
			return fileManagerError(ctx, http.StatusBadRequest, errors.New("invalid deletion path"))
		}
		if isFileManagerSystemFolder(absolute, root) {
			return fileManagerSystemFolderError(ctx, absolute)
		}
		if isRemoteShareRoot(absolute) {
			return fileManagerError(ctx, http.StatusForbidden, errRemoteShareRoot)
		}
		if hasFileManagerShareWithin(absolute) {
			return fileManagerError(ctx, http.StatusConflict, errors.New("remove SMB shares before deleting shared items"))
		}
		if err := ensureNoSymlinks(absolute); err != nil {
			return fileManagerError(ctx, http.StatusBadRequest, err)
		}
		resolved = append(resolved, absolute)
	}
	for _, absolute := range resolved {
		if err := os.RemoveAll(absolute); err != nil {
			return fileManagerError(ctx, http.StatusInternalServerError, err)
		}
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

func PostFileManagerUpload(ctx echo.Context) error {
	ctx.Request().Body = http.MaxBytesReader(ctx.Response(), ctx.Request().Body, fileManagerUploadLimit)
	parent, err := resolveFileManagerPath(ctx.FormValue("parent"), true)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	header, err := ctx.FormFile("file")
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("file is required"))
	}
	name, err := validateFileManagerName(header.Filename)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	virtualParent, _ := virtualFileManagerPath(parent)
	destination, err := resolveFileManagerPath(strings.TrimSuffix(virtualParent, "/")+"/"+name, false)
	if err != nil {
		return fileManagerError(ctx, http.StatusConflict, errors.New("file already exists; upload will not overwrite it"))
	}
	input, err := header.Open()
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fileManagerError(ctx, http.StatusConflict, errors.New("file already exists; upload will not overwrite it"))
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(destination)
		if copyErr != nil {
			return fileManagerError(ctx, http.StatusInternalServerError, copyErr)
		}
		return fileManagerError(ctx, http.StatusInternalServerError, closeErr)
	}
	return ctx.JSON(http.StatusCreated, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

func GetFileManagerDownload(ctx echo.Context) error {
	absolute, err := resolveFileManagerPath(ctx.QueryParam("path"), true)
	if err != nil {
		return fileManagerError(ctx, http.StatusBadRequest, err)
	}
	info, err := os.Stat(absolute)
	if err != nil || info.IsDir() {
		return fileManagerError(ctx, http.StatusBadRequest, errors.New("only individual files can be downloaded safely"))
	}
	input, err := os.Open(absolute)
	if err != nil {
		return fileManagerError(ctx, http.StatusInternalServerError, err)
	}
	defer input.Close()
	ctx.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(filepath.Base(absolute))))
	ctx.Response().Header().Set(echo.HeaderContentType, "application/octet-stream")
	ctx.Response().Header().Set(echo.HeaderContentLength, fmt.Sprintf("%d", info.Size()))
	return ctx.Stream(http.StatusOK, "application/octet-stream", input)
}
