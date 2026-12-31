package service

import (
	"github.com/IceWhaleTech/CasaOS-AppManagement/codegen"
	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
)

type App types.ServiceConfig

func (a *App) StoreInfo() (codegen.AppStoreInfo, error) {
	var storeInfo codegen.AppStoreInfo

	// add image to store info for check stable version function.
	storeInfo.Image = a.Image

	// Apps from a plain Compose file have no x-casaos metadata. That is normal.
	ex, ok := a.Extensions[common.ComposeExtensionNameXCasaOS]
	if !ok {
		return storeInfo, nil
	}

	if err := loader.Transform(ex, &storeInfo); err != nil {
		return storeInfo, err
	}

	return storeInfo, nil
}
