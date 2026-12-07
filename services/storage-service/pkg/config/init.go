package config

import (
	"fmt"
	"log"
	"os"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-LocalStorage/model"
	"gopkg.in/ini.v1"
)

var (
	CommonInfo = &model.CommonModel{
		RuntimePath: platform.RuntimeDir(),
	}

	AppInfo = &model.APPModel{
		DBPath:      platform.DataDir(),
		LogPath:     platform.LogDir(),
		LogSaveName: "local-storage",
		LogFileExt:  "log",
		ShellPath:   platform.ShellDir(),
	}

	ServerInfo = &model.ServerModel{
		USBAutoMount:   "True",
		EnableMergerFS: "False",
	}
)

var (
	Cfg            *ini.File
	ConfigFilePath string
)

func InitSetup(config string, sample string) {
	ConfigFilePath = LocalStorageConfigFilePath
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

	Cfg, err = ini.Load(ConfigFilePath)
	if err != nil {
		panic(err)
	}

	mapTo("common", CommonInfo)
	mapTo("app", AppInfo)
	mapTo("server", ServerInfo)
}

func SaveSetup(config string) {
	reflectFrom("common", CommonInfo)
	reflectFrom("app", AppInfo)
	reflectFrom("server", ServerInfo)

	configFilePath := LocalStorageConfigFilePath
	if len(config) > 0 {
		configFilePath = config
	}

	if err := platform.WriteToFileAtomic(configFilePath, 0o644, Cfg); err != nil {
		log.Printf("error when saving to %s", configFilePath)
		panic(err)
	}
}

// 映射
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
