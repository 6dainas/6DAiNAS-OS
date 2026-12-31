package config

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-AppManagement/common"
	"github.com/IceWhaleTech/CasaOS-AppManagement/model"
	"gopkg.in/ini.v1"
)

var (
	CommonInfo = &model.CommonModel{
		RuntimePath: platform.RuntimeDir(),
	}

	AppInfo = &model.APPModel{
		AppStorePath: platform.AppStoreDir(),
		AppsPath:     platform.AppsDir(),
		LogPath:      platform.LogDir(),
		LogSaveName:  common.AppManagementServiceName,
		LogFileExt:   "log",
	}

	ServerInfo = &model.ServerModel{
		AppStoreList: []string{},
	}

	CasaOSGlobalVariables = &model.CasaOSGlobalVariables{}

	Cfg            *ini.File
	ConfigFilePath string
)

func ReloadConfig() {
	var err error
	Cfg, err = ini.LoadSources(ini.LoadOptions{Insensitive: true, AllowShadows: true}, ConfigFilePath)
	if err != nil {
		fmt.Println("failed to reload config", err)
	} else {
		mapTo("common", CommonInfo)
		mapTo("app", AppInfo)
		mapTo("server", ServerInfo)
	}
}

func InitSetup(config string, sample string) {
	ConfigFilePath = AppManagementConfigFilePath
	if len(config) > 0 {
		ConfigFilePath = config
	}

	// create default config file if not exist. Written atomically (#32): a
	// crash mid-write must not leave an empty config behind.
	if _, err := os.Stat(ConfigFilePath); os.IsNotExist(err) {
		fmt.Println("config file not exist, create it")
		if err := platform.WriteFileAtomic(ConfigFilePath, []byte(sample), 0o644); err != nil {
			panic(err)
		}
	}

	var err error

	Cfg, err = ini.LoadSources(ini.LoadOptions{Insensitive: true, AllowShadows: true}, ConfigFilePath)
	if err != nil {
		panic(err)
	}

	mapTo("common", CommonInfo)
	mapTo("app", AppInfo)
	mapTo("server", ServerInfo)

	if removed, err := RemoveLegacyDefaultAppStores(); err != nil {
		fmt.Println("failed to remove the app stores earlier releases configured by default:", err)
	} else if len(removed) > 0 {
		fmt.Println("removed app stores that earlier releases configured by default:", strings.Join(removed, ", "))
	}
}

func SaveSetup() error {
	reflectFrom("common", CommonInfo)
	reflectFrom("app", AppInfo)
	// ReflectFrom adds values but never deletes a key, so a store removed from
	// the list would come back from the file on the next load. Rebuild it.
	Cfg.Section("server").DeleteKey("appstore")
	reflectFrom("server", ServerInfo)
	if len(ServerInfo.AppStoreList) == 0 {
		Cfg.Section("server").DeleteKey("appstore")
	}

	return platform.WriteToFileAtomic(ConfigFilePath, 0o644, Cfg)
}

func mapTo(section string, v interface{}) {
	err := Cfg.Section(section).MapTo(v)
	if err != nil {
		log.Fatalf("Cfg.MapTo %s err: %v", section, err)
	}
}

func reflectFrom(section string, v interface{}) {
	err := Cfg.Section(section).ReflectFrom(v)
	if err != nil {
		log.Fatalf("Cfg.ReflectFrom %s err: %v", section, err)
	}
}
