package config

import "github.com/6dainas/6DAiNAS-OS/pkg/platform"

// LocalStorageConfigFilePath is the path to local-storage.conf.
//
// Resolves via pkg/platform so the SIXDAINAS_CONFIG_DIR env var can
// redirect it without recompiling. Defaults to /etc/casaos/local-storage.conf
// today (legacy paths preserved — see docs/Refactor-Planning.md).
var LocalStorageConfigFilePath = platform.ServiceConfFile("local-storage")
