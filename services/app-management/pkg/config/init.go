package config

import (
	"bufio"
	"bytes"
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

	// Global is a map to inject environment variables to the app.
	Global = make(map[string]string)

	CasaOSGlobalVariables = &model.CasaOSGlobalVariables{}

	Cfg               *ini.File
	ConfigFilePath    string
	GlobalEnvFilePath string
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

func InitGlobal(config string) {
	// read file
	// file content like this:
	// OPENAI_API_KEY=123456

	// read file
	GlobalEnvFilePath = AppManagementGlobalEnvFilePath
	if len(config) > 0 {
		ConfigFilePath = config
	}

	// from file read key and value
	// set to Global
	file, err := os.Open(GlobalEnvFilePath)
	// there can't to panic err. because the env file is a new file
	// very much user didn't have the file.
	if err != nil {
		// log.Fatal will exit the program. So we only can to log the error.
		log.Println("open global env file error:", err)
	} else {
		defer file.Close()
		scanner := bufio.NewScanner(file)
		scanner.Split(bufio.ScanLines)

		for scanner.Scan() {
			line := scanner.Text()
			parts := strings.Split(line, "=")
			Global[parts[0]] = parts[1]
		}
	}
}

func SaveGlobal() error {
	// file content like this:
	// OPENAI_API_KEY=123456
	var buf bytes.Buffer
	for key, value := range Global {
		fmt.Fprintf(&buf, "%s=%s\n", key, value)
	}

	// The global env can hold API keys: create it readable by root only.
	return platform.WriteFileAtomic(AppManagementGlobalEnvFilePath, buf.Bytes(), 0o600)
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
