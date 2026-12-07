package model

type CommonModel struct {
	RuntimePath string
}

type APPModel struct {
	LogPath      string
	LogSaveName  string
	LogFileExt   string
	AppStorePath string
	AppsPath     string
}

type ServerModel struct {
	AppStoreList []string `ini:"appstore,,allowshadow"`
	// LegacyAppStoresRemoved records that config.RemoveLegacyDefaultAppStores
	// has run on this installation.
	LegacyAppStoresRemoved bool `ini:"legacy_appstores_removed"`
}

type GlobalModel struct {
	OpenAIAPIKey string
}

type CasaOSGlobalVariables struct {
	AppChange bool
}
