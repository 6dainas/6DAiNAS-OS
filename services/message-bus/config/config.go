package config

import "github.com/6dainas/6DAiNAS-OS/pkg/platform"

// MessageBusConfigFilePath is the path to message-bus.conf.
//
// Resolves via pkg/platform so the SIXDAINAS_CONFIG_DIR env var can
// redirect it without recompiling. Defaults to /etc/casaos/message-bus.conf
// today (legacy paths preserved — see docs/Refactor-Planning.md).
var MessageBusConfigFilePath = platform.ServiceConfFile("message-bus")
