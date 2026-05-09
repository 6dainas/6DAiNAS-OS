package v1

import (
	"net/http"

	"github.com/iampmpksamy/6dainas-os/services/main/model"
	"github.com/iampmpksamy/6dainas-os/services/main/pkg/utils/common_err"
	"github.com/labstack/echo/v4"
)

type AppStoreItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Version     string `json:"version"`
	Author      string `json:"author"`
}

var localAppStore = []AppStoreItem{
	{ID: "nextcloud", Name: "Nextcloud", Icon: "https://icon.6dainas.io/main/all/nextcloud.png", Description: "File sharing and collaboration platform", Category: "Storage", Version: "latest", Author: "Nextcloud GmbH"},
	{ID: "jellyfin", Name: "Jellyfin", Icon: "https://icon.6dainas.io/main/all/jellyfin.png", Description: "Free software media system", Category: "Media", Version: "latest", Author: "Jellyfin Team"},
	{ID: "plex", Name: "Plex", Icon: "https://icon.6dainas.io/main/all/plex.png", Description: "Media server for your collection", Category: "Media", Version: "latest", Author: "Plex Inc"},
	{ID: "portainer", Name: "Portainer", Icon: "https://icon.6dainas.io/main/all/portainer.png", Description: "Docker container management UI", Category: "Tools", Version: "latest", Author: "Portainer.io"},
	{ID: "filebrowser", Name: "File Browser", Icon: "https://icon.6dainas.io/main/all/filebrowser.png", Description: "Web-based file manager", Category: "Storage", Version: "latest", Author: "File Browser"},
	{ID: "heimdall", Name: "Heimdall", Icon: "https://icon.6dainas.io/main/all/heimdall.png", Description: "Application dashboard and launcher", Category: "Dashboard", Version: "latest", Author: "linuxserver.io"},
	{ID: "transmission", Name: "Transmission", Icon: "https://icon.6dainas.io/main/all/transmission.png", Description: "Fast and lightweight BitTorrent client", Category: "Download", Version: "latest", Author: "Transmission Project"},
	{ID: "sonarr", Name: "Sonarr", Icon: "https://icon.6dainas.io/main/all/sonarr.png", Description: "Automatic TV series downloader", Category: "Media", Version: "latest", Author: "Sonarr"},
	{ID: "radarr", Name: "Radarr", Icon: "https://icon.6dainas.io/main/all/radarr.png", Description: "Automatic movie downloader", Category: "Media", Version: "latest", Author: "Radarr"},
	{ID: "gitea", Name: "Gitea", Icon: "https://icon.6dainas.io/main/all/gitea.png", Description: "Self-hosted Git service", Category: "Development", Version: "latest", Author: "Gitea"},
}

func GetAppStore(ctx echo.Context) error {
	return ctx.JSON(http.StatusOK, model.Result{Success: common_err.SUCCESS, Message: common_err.GetMsg(common_err.SUCCESS), Data: localAppStore})
}
