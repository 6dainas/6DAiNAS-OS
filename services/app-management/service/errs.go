package service

import (
	"fmt"

	"github.com/iampmpksamy/6dainas-os/services/app-management/common"
)

var (
	ErrComposeAppNotFound                  = fmt.Errorf("compose app not found")
	ErrComposeAppNotMatch                  = fmt.Errorf("compose app not match")
	ErrComposeAppNameMissing               = fmt.Errorf("compose app name is not specified — add a top-level 'name:' field to docker-compose.yml")
	ErrComposeAppNameInvalid               = fmt.Errorf("compose app name is not a valid app ID (must be lowercase alphanumeric, hyphens or underscores, starting with a letter or digit)")
	ErrComposeExtensionNameXCasaOSNotFound = fmt.Errorf("extension `%s` not found", common.ComposeExtensionNameXCasaOS)
	ErrComposeFileNotFound                 = fmt.Errorf("compose file not found")
	ErrInvalidComposeAppStatus             = fmt.Errorf("invalid compose app status")
	ErrMainAppNotFound                     = fmt.Errorf("main app not found")
	ErrNotFoundInAppStore                  = fmt.Errorf("not found in app store")
	ErrSetStoreAppID                       = fmt.Errorf("failed to set store app ID")
	ErrStoreInfoNotFound                   = fmt.Errorf("store info not found")
	ErrMainServiceNotSpecified             = fmt.Errorf("main service not been specified")
)
