package common

import (
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/spf13/afero"
	"github.com/spf13/viper"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

const (
	ConfigKeyLogPath     = "gateway.LogPath"
	ConfigKeyLogSaveName = "gateway.LogSaveName"
	ConfigKeyLogFileExt  = "gateway.LogFileExt"
	ConfigKeyGatewayPort = "gateway.Port"

	// ConfigKeyAllowedOrigins lists extra browser origins allowed to call
	// the APIs, e.g. the public URL of a reverse proxy that doesn't pass
	// the original Host header through.
	ConfigKeyAllowedOrigins = "gateway.AllowedOrigins"
	ConfigKeyRuntimePath    = "common.RuntimePath"

	// HTTPS (#36); see docs/HTTPS.md.
	ConfigKeyHTTPS       = "gateway.HTTPS"
	ConfigKeyHTTPSPort   = "gateway.HTTPSPort"
	ConfigKeyHTTPSCert   = "gateway.HTTPSCert"
	ConfigKeyHTTPSKey    = "gateway.HTTPSKey"
	ConfigKeyACMEDomains = "gateway.ACMEDomains"
	ConfigKeyACMEEmail   = "gateway.ACMEEmail"
	ConfigKeyHSTS        = "gateway.HSTS"

	GatewayName       = "gateway"
	GatewayConfigType = "ini"
)

func LoadConfig() (*viper.Viper, error) {
	config := viper.New()

	config.SetDefault(ConfigKeyLogPath, platform.LogDir())
	config.SetDefault(ConfigKeyLogSaveName, GatewayName)
	config.SetDefault(ConfigKeyLogFileExt, "log")

	config.SetDefault(ConfigKeyRuntimePath, platform.RuntimeDir()) // See https://refspecs.linuxfoundation.org/FHS_3.0/fhs/ch05s13.html

	config.SetConfigName(GatewayName)
	config.SetConfigType(GatewayConfigType)

	if currentDirectory, err := os.Getwd(); err != nil {
		log.Println(err)
	} else {
		config.AddConfigPath(currentDirectory)
		config.AddConfigPath(filepath.Join(currentDirectory, "conf"))
	}

	if configPath, success := os.LookupEnv("CASAOS_CONFIG_PATH"); success {
		config.AddConfigPath(configPath)
	}

	config.AddConfigPath(platform.ConfigDir())

	if err := config.ReadInConfig(); err != nil {
		return nil, err
	}

	return config, nil
}

// TLSDir is where the gateway keeps certificates it makes or obtains: next to
// the config file. The config file may be a link into the one directory the
// gateway is allowed to write, so the link is followed.
func TLSDir(config *viper.Viper) string {
	path := config.ConfigFileUsed()
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return filepath.Join(filepath.Dir(path), "tls")
}

// WriteConfigAtomic saves config back to the file it was read from. viper's
// own WriteConfig truncates the file in place, so a crash or a full disk
// could leave an empty gateway.ini (#32). viper can only marshal into a
// file, so the content is rendered on an in-memory filesystem first and then
// written with platform.WriteFileAtomic.
func WriteConfigAtomic(config *viper.Viper) error {
	path := config.ConfigFileUsed()
	if path == "" {
		return errors.New("gateway config was not loaded from a file")
	}

	mem := afero.NewMemMapFs()
	out := viper.New()
	out.SetFs(mem)
	out.SetConfigType(GatewayConfigType)
	if err := out.MergeConfigMap(config.AllSettings()); err != nil {
		return err
	}
	scratch := "/" + GatewayName + "." + GatewayConfigType
	if err := out.WriteConfigAs(scratch); err != nil {
		return err
	}
	data, err := afero.ReadFile(mem, scratch)
	if err != nil {
		return err
	}
	return platform.WriteFileAtomic(path, data, 0o644)
}
