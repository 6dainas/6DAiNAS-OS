package config

import "github.com/6dainas/6DAiNAS-OS/pkg/platform"

// UserServiceConfigFilePath is the path to user-service.conf.
//
// Resolves via pkg/platform so the SIXDAINAS_CONFIG_DIR env var can
// redirect it without recompiling. Defaults to /etc/casaos/user-service.conf
// today (legacy paths preserved — see docs/Refactor-Planning.md).
var UserServiceConfigFilePath = platform.ServiceConfFile("user-service")
