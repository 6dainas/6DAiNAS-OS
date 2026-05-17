package config

import (
	"path/filepath"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

var (
	AppManagementConfigFilePath    = filepath.Join(platform.ConfigDir(), "app-management.conf")
	AppManagementGlobalEnvFilePath = filepath.Join(platform.ConfigDir(), "env")
	RemoveRuntimeIfNoNvidiaGPUFlag = false
)
