package v1

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	json2 "encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"math"
	"net/http"
	url2 "net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/common_err"
	"github.com/IceWhaleTech/CasaOS-Common/utils/jwt"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS-UserService/common"
	"github.com/IceWhaleTech/CasaOS-UserService/model"
	"github.com/IceWhaleTech/CasaOS-UserService/model/system_model"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/config"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/encryption"
	"github.com/IceWhaleTech/CasaOS-UserService/pkg/utils/file"
	model2 "github.com/IceWhaleTech/CasaOS-UserService/service/model"
	"github.com/labstack/echo/v4"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"

	"github.com/IceWhaleTech/CasaOS-UserService/service"
)

// @Summary register user
// @Router /user/register/ [post]
func PostUserRegister(ctx echo.Context) error {
	json := make(map[string]string)
	ctx.Bind(&json)

	username := json["username"]
	pwd := json["password"]
	key := json["key"]

	// Registration only creates the first account. Holding the lock across
	// the user-count check and the insert stops two requests from both
	// seeing an empty system.
	service.RegistrationMu.Lock()
	defer service.RegistrationMu.Unlock()

	if service.MyService.User().GetUserCount() > 0 {
		service.RegisterKeys.Clear()
		return ctx.JSON(common_err.CLIENT_ERROR,
			model.Result{Success: common_err.USER_EXIST, Message: "This device is already set up"})
	}
	if !service.RegisterKeys.Valid(key) {
		return ctx.JSON(common_err.CLIENT_ERROR,
			model.Result{Success: common_err.KEY_NOT_EXIST, Message: common_err.GetMsg(common_err.KEY_NOT_EXIST)})
	}

	if len(username) == 0 || len(pwd) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR,
			model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	if len(pwd) < encryption.MinPasswordLength {
		return ctx.JSON(common_err.CLIENT_ERROR,
			model.Result{Success: common_err.PWD_IS_TOO_SIMPLE, Message: common_err.GetMsg(common_err.PWD_IS_TOO_SIMPLE)})
	}
	oldUser := service.MyService.User().GetUserInfoByUserName(username)
	if oldUser.Id > 0 {
		return ctx.JSON(common_err.CLIENT_ERROR,
			model.Result{Success: common_err.USER_EXIST, Message: common_err.GetMsg(common_err.USER_EXIST)})
	}

	user := model2.UserDBModel{}
	user.Username = username
	passwordHash, err := encryption.HashPassword(pwd)
	if err != nil {
		logger.Error("failed to hash password", zap.Error(err))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	user.Password = passwordHash
	// Registration only ever creates the device's first account: the owner.
	user.Role = platform.RoleOwner

	user, err = service.MyService.User().CreateUser(user)
	if err != nil {
		return writeFailed(ctx, "create the owner account", err)
	}
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	file.MkDir(config.AppInfo.UserDataPath + "/" + strconv.Itoa(user.Id))
	// The device now has an owner: no outstanding setup key may be reused.
	service.RegisterKeys.Clear()
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

// writeFailed answers a request whose database write failed: the change did
// not happen, so the caller must not see success (#53).
func writeFailed(ctx echo.Context, what string, err error) error {
	logger.Error("failed to "+what, zap.Error(err))
	return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
}

// @Summary login
// @Produce  application/json
// @Accept application/json
// @Tags user
// @Param user_name query string true "User name"
// @Param pwd  query string true "password"
// @Success 200 {string} string "ok"
// @Router /user/login [post]
func PostUserLogin(ctx echo.Context) error {
	json := make(map[string]string)
	ctx.Bind(&json)

	username := json["username"]

	password := json["password"]
	// check params is empty
	if len(username) == 0 || len(password) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR,
			model.Result{
				Success: common_err.CLIENT_ERROR,
				Message: common_err.GetMsg(common_err.INVALID_PARAMS),
			})
	}
	client := ctx.RealIP()
	if wait := logins.begin(client, username); wait > 0 {
		ctx.Response().Header().Set(echo.HeaderRetryAfter, strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		return ctx.JSON(common_err.TOO_MANY_REQUEST,
			model.Result{
				Success: common_err.TOO_MANY_LOGIN_REQUESTS,
				Message: common_err.GetMsg(common_err.TOO_MANY_LOGIN_REQUESTS),
			})
	}
	user := service.MyService.User().GetUserAllInfoByName(username)
	if user.Id == 0 {
		// Same work and same answer as for a wrong password, so neither
		// tells whether the account exists (#35).
		user.Password = unknownUserHash()
	}
	valid, needsUpgrade := encryption.VerifyPassword(user.Password, password)
	if user.Id == 0 || !valid {
		return ctx.JSON(common_err.CLIENT_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST_OR_PWD_INVALID, Message: common_err.GetMsg(common_err.USER_NOT_EXIST_OR_PWD_INVALID)})
	}
	logins.succeeded(client, username)
	if needsUpgrade {
		passwordHash, err := encryption.HashPassword(password)
		if err != nil {
			logger.Error("failed to upgrade password hash", zap.Error(err))
			return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
		}
		user.Password = passwordHash
		// The old hash still verifies, so a failed upgrade need not block
		// the login; it is retried on the next one.
		if err := service.MyService.User().UpdateUserPassword(user); err != nil {
			logger.Error("failed to store the upgraded password hash", zap.Error(err))
		}
	}

	// A new session: its tokens can be revoked together on logout (#18).
	tokens, err := issueTokens(ctx, user.Username, user.Id, "")
	if errors.Is(err, errSuspended) {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: err.Error()})
	}
	if err != nil {
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
	if err := service.MyService.User().SignedIn(user.Id); err != nil {
		logger.Error("failed to save the time of the sign-in", zap.Error(err))
	}
	token := verifyInformation(tokens)
	setSessionCookie(ctx, tokens)
	data := make(map[string]interface{}, 2)
	user.Password = ""
	data["token"] = token

	// TODO:1 Database fields cannot be external
	data["user"] = user

	return ctx.JSON(common_err.SUCCESS,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    data,
		})
}

// @Summary edit user head
// @Produce  application/json
// @Accept multipart/form-data
// @Tags user
// @Param file formData file true "用户头像"
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /users/avatar [put]
const (
	maxAvatarDataURLBytes = 4 << 20 // base64 data URL
	maxAvatarSide         = 2048
)

func PutUserAvatar(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	json := make(map[string]string)
	ctx.Bind(&json)

	data := json["file"]
	// A base64 PNG avatar; the UI sends at most a 256x256 image.
	if len(data) > maxAvatarDataURLBytes {
		return ctx.JSON(http.StatusRequestEntityTooLarge, model.Result{Success: common_err.CLIENT_ERROR, Message: "avatar image is too large"})
	}
	imgBase64 := strings.Replace(data, "data:image/png;base64,", "", 1)
	decodeData, err := base64.StdEncoding.DecodeString(string(imgBase64))
	if err != nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.CLIENT_ERROR, Message: "avatar must be a base64 PNG image"})
	}

	// Check the dimensions before decoding, so a small compressed file can't
	// expand into a huge image. A bad image used to stop the service
	// (log.Fatal).
	cfg, _, err := image.DecodeConfig(bytes.NewReader(decodeData))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxAvatarSide || cfg.Height > maxAvatarSide {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.CLIENT_ERROR, Message: "avatar must be a PNG image of at most 2048x2048 pixels"})
	}
	img, _, err := image.Decode(bytes.NewReader(decodeData))
	if err != nil {
		return ctx.JSON(http.StatusBadRequest, model.Result{Success: common_err.CLIENT_ERROR, Message: "avatar must be a PNG image"})
	}

	ext := ".png"
	avatarPath := config.AppInfo.UserDataPath + "/" + id + "/avatar" + ext
	os.Remove(avatarPath)
	outFile, err := os.Create(avatarPath)
	if err != nil {
		logger.Error("create file error", zap.Error(err))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: "could not save the avatar"})
	}
	defer outFile.Close()

	if err := png.Encode(outFile, img); err != nil {
		logger.Error("encode error", zap.Error(err))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: "could not save the avatar"})
	}
	user.Avatar = avatarPath
	if err := service.MyService.User().UpdateUser(user); err != nil {
		return writeFailed(ctx, "save the avatar path", err)
	}
	return ctx.JSON(http.StatusOK,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    user,
		})
}

// @Summary get user head
// @Produce  application/json
// @Tags user
// @Param file formData file true "用户头像"
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /users/avatar [get]
func GetUserAvatar(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}

	// The stored path is served only from the user's own folder; anything
	// else (such as /etc/shadow saved through the old profile update) gets
	// the default avatar (#17).
	if avatar := avatarPath(user.Id, user.Avatar); avatar != "" {
		ctx.Response().Header().Set("Content-Disposition", "attachment; filename*=utf-8''"+url2.PathEscape(path.Base(avatar)))
		ctx.Response().Header().Set("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate, value")
		return ctx.File(avatar)

	}
	user.Avatar = filepath.Join(platform.ShareDir(), "www", "avatar.svg")
	if file.Exists(user.Avatar) {
		ctx.Response().Header().Set("Content-Disposition", "attachment; filename*=utf-8''"+url2.PathEscape(path.Base(user.Avatar)))
		ctx.Response().Header().Set("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate, value")
		return ctx.File(user.Avatar)

	}
	user.Avatar = filepath.Join(platform.WWWDir(), "avatar.svg")
	ctx.Response().Header().Set("Content-Disposition", "attachment; filename*=utf-8''"+url2.PathEscape(path.Base(user.Avatar)))
	ctx.Response().Header().Set("Cache-Control", "no-cache, no-store, max-age=0, must-revalidate, value")
	return ctx.File(user.Avatar)
}

// @Summary edit user name
// @Produce  application/json
// @Accept application/json
// @Tags user
// @Param old_name  query string true "Old user name"
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /user/name/:id [put]
func PutUserInfo(ctx echo.Context) error {
	// Who is being edited comes from the verified token, never from the
	// body, and only profile fields can change: not the id, role, avatar
	// path or password (#17). The UI sends the whole user object; other
	// fields are ignored.
	c, ok := currentCaller(ctx)
	if !ok || c.service {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST_OR_PWD_INVALID, Message: common_err.GetMsg(common_err.USER_NOT_EXIST_OR_PWD_INVALID)})
	}
	user := c.user

	var body struct {
		Username    string `json:"username"`
		Email       string `json:"email"`
		Nickname    string `json:"nickname"`
		Description string `json:"description"`
	}
	if err := json2.NewDecoder(ctx.Request().Body).Decode(&body); err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}

	if len(body.Username) > 0 && body.Username != user.Username {
		if len(body.Username) > usernameMax {
			return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
		}
		// Held until the name is saved, so two people can't take the same one.
		service.RegistrationMu.Lock()
		defer service.RegistrationMu.Unlock()
		if u := service.MyService.User().GetUserInfoByUserName(body.Username); u.Id > 0 {
			return ctx.JSON(common_err.CLIENT_ERROR,
				model.Result{Success: common_err.USER_EXIST, Message: common_err.GetMsg(common_err.USER_EXIST)})
		}
		user.Username = body.Username
	}
	if len(body.Email) > 0 {
		user.Email = body.Email
	}
	if len(body.Description) > 0 {
		user.Description = body.Description
	}
	if len(body.Nickname) > 0 {
		user.Nickname = body.Nickname
	}
	if err := service.MyService.User().UpdateUser(user); err != nil {
		return writeFailed(ctx, "update the user profile", err)
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: user})
}

// @Summary edit user password
// @Produce  application/json
// @Accept application/json
// @Tags user
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /user/password/:id [put]
func PutUserPassword(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	json := make(map[string]string)
	ctx.Bind(&json)
	oldPwd := json["old_password"]
	pwd := json["password"]
	if len(oldPwd) == 0 || len(pwd) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	if len(pwd) < encryption.MinPasswordLength {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.PWD_IS_TOO_SIMPLE, Message: common_err.GetMsg(common_err.PWD_IS_TOO_SIMPLE)})
	}
	user := service.MyService.User().GetUserAllInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	valid, _ := encryption.VerifyPassword(user.Password, oldPwd)
	if !valid {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.PWD_INVALID_OLD, Message: common_err.GetMsg(common_err.PWD_INVALID_OLD)})
	}
	passwordHash, err := encryption.HashPassword(pwd)
	if err != nil {
		logger.Error("failed to hash password", zap.Error(err))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	user.Password = passwordHash
	if err := service.MyService.User().UpdateUserPassword(user); err != nil {
		// The old password is still the valid one: report the failure and
		// leave the existing tokens alone.
		return writeFailed(ctx, "change the password", err)
	}
	user.Password = ""

	// Every token issued with the old password stops working, on every
	// device (#18). This device gets new tokens for its session.
	if _, err := platform.RevokeUserTokens(user.Id); err != nil {
		logger.Error("failed to revoke tokens after a password change", zap.Error(err))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	_, session := sessionOf(ctx)
	tokens, err := issueTokens(ctx, user.Username, user.Id, session)
	if err != nil {
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
	setSessionCookie(ctx, tokens)
	data := map[string]interface{}{"user": user, "token": verifyInformation(tokens)}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

// @Summary edit user nick
// @Produce  application/json
// @Accept application/json
// @Tags user
// @Param nick_name query string false "nick name"
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /user/nick [put]
func PutUserNick(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	json := make(map[string]string)
	ctx.Bind(&json)
	Nickname := json["nick_name"]
	if len(Nickname) == 0 {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(http.StatusOK,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	user.Nickname = Nickname
	if err := service.MyService.User().UpdateUser(user); err != nil {
		return writeFailed(ctx, "update the nickname", err)
	}
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: user})
}

// @Summary edit user description
// @Produce  application/json
// @Accept multipart/form-data
// @Tags user
// @Param description formData string false "Description"
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /user/desc [put]
func PutUserDesc(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	json := make(map[string]string)
	ctx.Bind(&json)
	desc := json["description"]
	if len(desc) == 0 {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(http.StatusOK,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	user.Description = desc

	if err := service.MyService.User().UpdateUser(user); err != nil {
		return writeFailed(ctx, "update the description", err)
	}

	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: user})
}

// @Summary get user info
// @Produce  application/json
// @Accept  application/json
// @Tags user
// @Success 200 {string} string "ok"
// @Router /user/info/:id [get]
func GetUserInfo(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	user := service.MyService.User().GetUserInfoById(id)

	return ctx.JSON(common_err.SUCCESS,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    user,
		})
}

/**
 * @description:
 * @param {*gin.Context} c
 * @param {string} Username
 * @return {*}
 * @method:
 * @router:
 */
func GetUserInfoByUsername(ctx echo.Context) error {
	username := ctx.Param("username")
	if len(username) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	// Users may look themselves up; looking up others needs the admin role.
	c, ok := currentCaller(ctx)
	if !ok || (!c.isAdmin() && c.user.Username != username) {
		return forbidden(ctx)
	}
	user := service.MyService.User().GetUserInfoByUserName(username)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}

	return ctx.JSON(common_err.SUCCESS,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    user,
		})
}

/**
 * @description: get all Usernames
 * @method:GET
 * @router:/user/all/name
 */
func GetUserAllUsername(ctx echo.Context) error {
	users := service.MyService.User().GetAllUserName()
	names := []string{}
	for _, v := range users {
		names = append(names, v.Username)
	}
	return ctx.JSON(common_err.SUCCESS,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    names,
		})
}

/**
 * @description:get custom file by user
 * @param {path} name string "file name"
 * @method: GET
 * @router: /user/custom/:key
 */
func GetUserCustomConf(ctx echo.Context) error {
	name := ctx.Param("key")
	if len(name) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	id := ctx.Request().Header.Get("user_id")

	user := service.MyService.User().GetUserInfoById(id)
	//	user := service.MyService.User().GetUserInfoByUsername(Username)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	filePath, err := userFile(user.Id, name, ".json")
	if err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}

	data := file.ReadFullFile(filePath)
	if !gjson.ValidBytes(data) {
		return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: string(data)})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: json2.RawMessage(string(data))})
}

/**
 * @description:create or update custom conf by user
 * @param {path} name string "file name"
 * @method:POST
 * @router:/user/custom/:key
 */
func PostUserCustomConf(ctx echo.Context) error {
	name := ctx.Param("key")
	if len(name) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	id := ctx.Request().Header.Get("user_id")
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	data, _ := io.ReadAll(ctx.Request().Body)
	if err := file.IsNotExistMkDir(userDir(user.Id)); err != nil {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	filePath, err := userFile(user.Id, name, ".json")
	if err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}

	if err := file.WriteToPath(data, filepath.Dir(filePath), filepath.Base(filePath)); err != nil {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}

	if name == "system" {
		dataMap := make(map[string]string, 1)
		dataMap["system"] = string(data)
		response, err := service.MyService.MessageBus().PublishEventWithResponse(context.Background(), common.SERVICENAME, "zimaos:user:save_config", dataMap)
		if err != nil {
			logger.Error("failed to publish event to message bus", zap.Error(err), zap.Any("event", string(data)))
		}
		if response.StatusCode() != http.StatusOK {
			logger.Error("failed to publish event to message bus", zap.String("status", response.Status()), zap.Any("response", response))
		}

	}

	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: json2.RawMessage(string(data))})
}

/**
 * @description: delete user custom config
 * @param {path} key string
 * @method:delete
 * @router:/user/custom/:key
 */
func DeleteUserCustomConf(ctx echo.Context) error {
	name := ctx.Param("key")
	if len(name) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	id := ctx.Request().Header.Get("user_id")
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR,
			model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	filePath, err := userFile(user.Id, name, ".json")
	if err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	err = os.Remove(filePath)
	if err != nil {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

/**
 * @description:
 * @param {path} id string "user id"
 * @method:DELETE
 * @router:/user/delete/:id
 */
func DeleteUser(ctx echo.Context) error {
	// Owners and admins only (see RequireAdmin on the route), and only an
	// owner may delete an owner. The last owner can't be removed: with no
	// account left the device returns to first-run setup, which anyone on
	// the network could complete (#17).
	service.RegistrationMu.Lock()
	defer service.RegistrationMu.Unlock()
	id := ctx.Param("id")
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	if user.Role == platform.RoleOwner {
		if c, ok := currentCaller(ctx); !ok || (!c.service && c.user.Role != platform.RoleOwner) {
			return forbidden(ctx)
		}
		if user.Status != model2.StatusSuspended && service.MyService.User().GetOwnerCount() <= 1 {
			return ctx.JSON(http.StatusConflict, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: "the last owner account can't be deleted"})
		}
	}
	if err := service.MyService.User().DeleteUserById(id); err != nil {
		return writeFailed(ctx, "delete the user", err)
	}
	// The deleted account's tokens stop working at once (#18). This also
	// keeps its id from being given to a new account.
	if _, err := platform.RevokeUserTokens(user.Id); err != nil {
		logger.Error("failed to revoke the deleted user's tokens", zap.Error(err), zap.Int("user_id", user.Id))
	}
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: id})
}

/**
 * @description:update user image
 * @method:POST
 * @router:/user/current/image/:key
 */
func PutUserImage(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	json := make(map[string]string)
	ctx.Bind(&json)

	path := json["path"]
	key := ctx.Param("key")
	if len(path) == 0 || len(key) == 0 {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	// The picture is picked in the file manager: it must come from the data
	// folders, not from anywhere on the system (#17).
	path, err := platform.ResolveWithin(path, platform.FileRoots())
	if err != nil {
		return ctx.JSON(http.StatusForbidden, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: common_err.GetMsg(common_err.INSUFFICIENT_PERMISSIONS)})
	}
	if !file.Exists(path) {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.FILE_DOES_NOT_EXIST, Message: common_err.GetMsg(common_err.FILE_DOES_NOT_EXIST)})
	}

	_, err = file.GetImageExt(path)
	if err != nil {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.NOT_IMAGE, Message: common_err.GetMsg(common_err.NOT_IMAGE)})
	}

	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	fstat, _ := os.Stat(path)
	if fstat.Size() > 10<<20 {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.IMAGE_TOO_LARGE, Message: common_err.GetMsg(common_err.IMAGE_TOO_LARGE)})
	}
	ext, err := imageSuffix(path)
	if err != nil {
		return ctx.JSON(http.StatusOK, model.Result{Success: common_err.NOT_IMAGE, Message: common_err.GetMsg(common_err.NOT_IMAGE)})
	}
	filePath, err := userFile(user.Id, key, ext)
	if err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	file.CopySingleFile(path, filePath, "overwrite")

	data := make(map[string]string, 3)
	data["path"] = filePath
	data["file_name"] = key + ext
	data["online_path"] = "/v1/users/image?path=" + filePath
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

/**
* @description:
* @param {*gin.Context} c
* @param {file} file
* @param {string} key
* @param {string} type:avatar,background
* @return {*}
* @method:
* @router:
 */
func PostUserUploadImage(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	f, err := ctx.FormFile("file")
	key := ctx.Param("key")
	t := ctx.FormValue("type")
	if len(key) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	if err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.CLIENT_ERROR, Message: common_err.GetMsg(common_err.CLIENT_ERROR), Data: err.Error()})
	}

	ext, err := imageSuffix(f.Filename)
	if err != nil {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.NOT_IMAGE, Message: common_err.GetMsg(common_err.NOT_IMAGE)})
	}
	user := service.MyService.User().GetUserInfoById(id)

	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	if t == "avatar" {
		key = "avatar"
	}
	path, err := userFile(user.Id, key, ext)
	if err != nil {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}

	file.SaveUploadedFile(f, path)

	data := make(map[string]string, 3)
	data["path"] = path
	data["file_name"] = key + ext
	data["online_path"] = "/v1/users/image?path=" + path
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: data})
}

/**
 * @description: get current user's image
 * @method:GET
 * @router:/user/image/:id
 */
func GetUserImage(ctx echo.Context) error {
	filePath := ctx.QueryParam("path")
	if len(filePath) == 0 {
		return ctx.JSON(http.StatusNotFound, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	c, ok := currentCaller(ctx)
	if !ok || c.service {
		return ctx.JSON(http.StatusNotFound, model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	// Only an image in the caller's own folder, and never through a
	// symlink (#39).
	f, info, err := openUserImage(c.user.Id, filePath)
	if err != nil {
		return ctx.JSON(http.StatusNotFound, model.Result{Success: common_err.FILE_DOES_NOT_EXIST, Message: common_err.GetMsg(common_err.FILE_DOES_NOT_EXIST)})
	}
	defer f.Close()

	// @tiger - RESTful 规范下不应该返回文件本身内容，而是返回文件的静态URL，由前端去解析
	ctx.Response().Header().Set("Content-Disposition", "attachment; filename*=utf-8''"+url2.PathEscape(info.Name()))
	http.ServeContent(ctx.Response(), ctx.Request(), info.Name(), info.ModTime(), f)
	return nil
}

func DeleteUserImage(ctx echo.Context) error {
	id := ctx.Request().Header.Get("user_id")
	path := ctx.QueryParam("path")
	if len(path) == 0 {
		return ctx.JSON(common_err.CLIENT_ERROR, model.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS)})
	}
	user := service.MyService.User().GetUserInfoById(id)
	if user.Id == 0 {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.USER_NOT_EXIST, Message: common_err.GetMsg(common_err.USER_NOT_EXIST)})
	}
	// Only files in the user's own folder; the old substring check let
	// "<anything>/<user dir>/../../etc/x" through (#17).
	path, err := platform.ResolveEntryWithin(path, []string{userDir(user.Id)})
	if err != nil {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.INSUFFICIENT_PERMISSIONS, Message: common_err.GetMsg(common_err.INSUFFICIENT_PERMISSIONS)})
	}
	if !file.Exists(path) {
		return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.FILE_DOES_NOT_EXIST, Message: common_err.GetMsg(common_err.FILE_DOES_NOT_EXIST)})
	}
	os.Remove(path)
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

/**
 * @description:
 * @param {*gin.Context} c
 * @param {string} refresh_token
 * @return {*}
 * @method:
 * @router:
 */
func PostUserRefreshToken(ctx echo.Context) error {
	js := make(map[string]string)
	ctx.Bind(&js)
	refresh := js["refresh_token"]

	claims, err := jwt.ParseToken(
		refresh,
		func() (*ecdsa.PublicKey, error) {
			_, publicKey := service.MyService.User().GetKeyPair()
			return publicKey, nil
		})
	if err != nil {
		return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE), Data: err.Error()})
	}
	if !claims.VerifyExpiresAt(time.Now(), true) {
		return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}
	// A refresh token of a logged-out session, or from before a password
	// change, is refused, and so is one for a deleted account (#18).
	if platform.CheckToken(claims.Issuer, platform.IssuerRefresh, claims.ID, claims.RegisteredClaims.ID) != nil {
		return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}
	user := service.MyService.User().GetUserInfoById(strconv.Itoa(claims.ID))
	if user.Id == 0 {
		return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}

	// Same session; tokens from before #18 have none and start one.
	_, session := platform.ParseTokenID(claims.RegisteredClaims.ID)
	tokens, err := issueTokens(ctx, user.Username, user.Id, session)
	if errors.Is(err, errSuspended) {
		return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}
	if err != nil {
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
	setSessionCookie(ctx, tokens)

	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: verifyInformation(tokens)})
}

var errSuspended = errors.New("This account is suspended. Ask an administrator of this NAS.")

// issueTokens signs tokens for a session and puts it on the list of sessions.
func issueTokens(ctx echo.Context, username string, userID int, session string) (service.SessionTokens, error) {
	privateKey, _ := service.MyService.User().GetKeyPair()
	version := platform.TokenVersion(userID)
	tokens, err := service.IssueSessionTokens(privateKey, username, userID, session)
	if err != nil {
		return tokens, err
	}
	// Checked after signing. An account suspended since then has its tokens
	// revoked next, these included.
	if u := service.MyService.User().GetUserInfoById(strconv.Itoa(userID)); u.Id == 0 || u.Status == model2.StatusSuspended {
		return service.SessionTokens{}, errSuspended
	}
	service.Sessions.Issued(tokens.Session, userID, version, ctx.RealIP(), ctx.Request().UserAgent())
	return tokens, nil
}

// verifyInformation is the token part of login and refresh responses.
func verifyInformation(t service.SessionTokens) system_model.VerifyInformation {
	return system_model.VerifyInformation{
		AccessToken:  t.Access,
		RefreshToken: t.Refresh,
		ExpiresAt:    t.ExpiresAt.Unix(),
	}
}

// setSessionCookie gives the browser the session cookie that downloads,
// media and websockets authenticate with, instead of a token in the URL.
func setSessionCookie(ctx echo.Context, t service.SessionTokens) {
	ctx.SetCookie(platform.NewBrowserCookie(t.Browser, service.BrowserTokenTTL, ctx.Scheme() == "https"))
}

// sessionOf returns the session of the access token the request was
// authenticated with ("" for tokens issued before sessions existed).
func sessionOf(ctx echo.Context) (*jwt.Claims, string) {
	claims, ok := ctx.Get("user").(*jwt.Claims)
	if !ok || claims == nil {
		return nil, ""
	}
	_, session := platform.ParseTokenID(claims.RegisteredClaims.ID)
	return claims, session
}

// PostUserLogout revokes every token of the caller's session (this device)
// and clears the session cookie (#18).
func PostUserLogout(ctx echo.Context) error {
	claims, session := sessionOf(ctx)
	if claims == nil {
		return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}
	var err error
	if session != "" {
		err = platform.RevokeSession(session, time.Now().Add(service.RefreshTokenTTL))
		service.Sessions.Ended(session)
	} else {
		// A token from before sessions existed can only be revoked with
		// all of the user's tokens.
		_, err = platform.RevokeUserTokens(claims.ID)
	}
	if err != nil {
		logger.Error("failed to revoke session", zap.Error(err))
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
	}
	ctx.SetCookie(platform.ClearBrowserCookie(ctx.Scheme() == "https"))
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

// PostUserSession sets the session cookie for the caller's session, for a
// UI that was logged in before the cookie existed or whose cookie expired.
func PostUserSession(ctx echo.Context) error {
	claims, session := sessionOf(ctx)
	if claims == nil {
		return ctx.JSON(http.StatusUnauthorized, model.Result{Success: common_err.VERIFICATION_FAILURE, Message: common_err.GetMsg(common_err.VERIFICATION_FAILURE)})
	}
	tokens, err := issueTokens(ctx, claims.Username, claims.ID, session)
	if err != nil {
		return ctx.JSON(http.StatusInternalServerError, model.Result{Success: common_err.SERVICE_ERROR, Message: err.Error()})
	}
	setSessionCookie(ctx, tokens)
	return ctx.JSON(common_err.SUCCESS, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

// @Summary 检查是否进入引导状态
// @Produce  application/json
// @Accept application/json
// @Tags sys
// @Security ApiKeyAuth
// @Success 200 {string} string "ok"
// @Router /sys/init/check [get]
func GetUserStatus(ctx echo.Context) error {
	data := make(map[string]interface{}, 2)

	if service.MyService.User().GetUserCount() > 0 {
		data["initialized"] = true
		data["key"] = ""
	} else {
		key, err := service.RegisterKeys.Issue()
		if err != nil {
			logger.Error("failed to issue setup key", zap.Error(err))
			return ctx.JSON(common_err.SERVICE_ERROR, model.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR)})
		}
		data["key"] = key
		data["initialized"] = false
	}
	// Anyone on the network can call this, so it says only whether the
	// device is set up. It used to count the GPUs too, running nvidia-smi
	// for every request (#40).
	return ctx.JSON(common_err.SUCCESS,
		model.Result{
			Success: common_err.SUCCESS,
			Message: common_err.GetMsg(common_err.SUCCESS),
			Data:    data,
		})
}
