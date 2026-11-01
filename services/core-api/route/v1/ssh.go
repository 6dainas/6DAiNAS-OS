package v1

import (
	"bytes"
	"net/http"
	"os/exec"
	"strconv"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/common_err"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	sshHelper "github.com/IceWhaleTech/CasaOS-Common/utils/ssh"
	"github.com/IceWhaleTech/CasaOS/pkg/utils"
	"github.com/labstack/echo/v4"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"

	modelCommon "github.com/IceWhaleTech/CasaOS-Common/model"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:   1024,
	WriteBufferSize:  1024,
	CheckOrigin:      func(r *http.Request) bool { return true },
	HandshakeTimeout: time.Duration(time.Second * 5),
}

func PostSshLogin(ctx echo.Context) error {
	j := make(map[string]string)
	ctx.Bind(&j)
	userName := j["username"]
	password := j["password"]
	port := j["port"]
	if userName == "" || password == "" || port == "" {
		return ctx.JSON(common_err.CLIENT_ERROR, modelCommon.Result{Success: common_err.INVALID_PARAMS, Message: common_err.GetMsg(common_err.INVALID_PARAMS), Data: "Username or password or port is empty"})
	}
	_, err := sshHelper.NewSshClient(userName, password, port)
	if err != nil {
		logger.Error("connect ssh error", zap.Any("error", err))
		return ctx.JSON(common_err.CLIENT_ERROR, modelCommon.Result{Success: common_err.CLIENT_ERROR, Message: common_err.GetMsg(common_err.CLIENT_ERROR), Data: "Please check if the username and port are correct, and make sure that ssh server is installed."})
	}
	return ctx.JSON(common_err.SUCCESS, modelCommon.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS)})
}

// sshLogin is the first message the terminal sends once the websocket is
// open. The credentials used to be query parameters, which put the host's
// SSH password in URLs and access logs (#18).
type sshLogin struct {
	Type     string `json:"type"`
	Username string `json:"username"`
	Password string `json:"password"`
	Port     string `json:"port"`
}

const sshLoginTimeout = 15 * time.Second

// Variables so tests can run without an SSH server.
var (
	sshLookPath  = exec.LookPath
	newSSHClient = sshHelper.NewSshClient
)

func WsSsh(ctx echo.Context) error {
	_, e := sshLookPath("ssh")
	if e != nil {
		return ctx.JSON(common_err.SERVICE_ERROR, modelCommon.Result{Success: common_err.SERVICE_ERROR, Message: common_err.GetMsg(common_err.SERVICE_ERROR), Data: "ssh server not found"})
	}

	wsConn, err := upgrader.Upgrade(ctx.Response().Writer, ctx.Request(), nil)
	if err != nil {
		return nil // Upgrade has already answered the request
	}
	defer wsConn.Close()
	logBuff := new(bytes.Buffer)

	quitChan := make(chan bool, 3)
	cols, _ := strconv.Atoi(utils.DefaultQuery(ctx, "cols", "200"))
	rows, _ := strconv.Atoi(utils.DefaultQuery(ctx, "rows", "32"))

	var login sshLogin
	_ = wsConn.SetReadDeadline(time.Now().Add(sshLoginTimeout))
	if err := wsConn.ReadJSON(&login); err != nil || login.Type != "login" ||
		login.Username == "" || login.Password == "" || login.Port == "" {
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte("username or password or port is empty"))
		return nil
	}
	_ = wsConn.SetReadDeadline(time.Time{})

	// One attempt: a failed login used to be retried in a loop forever.
	var client *ssh.Client
	client, err = newSSHClient(login.Username, login.Password, login.Port)
	if err != nil || client == nil {
		msg := "ssh login failed"
		if err != nil {
			msg = err.Error()
		}
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte(msg))
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte("\r\n\x1b[0m"))
		return nil
	}
	defer client.Close()

	ssConn, err := sshHelper.NewSshConn(cols, rows, client)
	if err != nil {
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte(err.Error()))
		return nil
	}
	defer ssConn.Close()

	go ssConn.ReceiveWsMsg(wsConn, logBuff, quitChan)
	go ssConn.SendComboOutput(wsConn, quitChan)
	go ssConn.SessionWait(quitChan)

	<-quitChan
	return nil
}
