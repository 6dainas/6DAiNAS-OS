package service

import (
	"github.com/iampmpksamy/6dainas-os/services/app-management/codegen"
	"github.com/iampmpksamy/6dainas-os/services/app-management/common"
	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/compose-spec/compose-go/loader"
	"github.com/compose-spec/compose-go/types"
)

type App types.ServiceConfig

func (a *App) StoreInfo() (codegen.AppStoreInfo, error) {
	var storeInfo codegen.AppStoreInfo

	ex, ok := a.Extensions[common.ComposeExtensionNameXCasaOS]
	if !ok {
		// fallback: support CasaOS-compatible compose files that use x-casaos extension
		ex, ok = a.Extensions["x-casaos"]
		if !ok {
			logger.Error("extension `x-6dainas` not found")
			// return storeInfo, ErrComposeExtensionNameXCasaOSNotFound
		}
	}

	// add image to store info for check stable version function.
	storeInfo.Image = a.Image

	if err := loader.Transform(ex, &storeInfo); err != nil {
		return storeInfo, err
	}

	return storeInfo, nil
}
