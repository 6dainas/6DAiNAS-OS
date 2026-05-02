package model

type CommonModel struct {
	RuntimePath string `ini:"RuntimePath"`
}

type APPModel struct {
	LogPath      string `ini:"LogPath"`
	LogSaveName  string `ini:"LogSaveName"`
	LogFileExt   string `ini:"LogFileExt"`
	AppStorePath string `ini:"AppStorePath"`
	AppsPath     string `ini:"AppsPath"`
}

type ServerModel struct {
	AppStoreList []string `ini:"AppStoreList,,allowshadow"`
}

type GlobalModel struct {
	OpenAIAPIKey string
}

type CasaOSGlobalVariables struct {
	AppChange bool
}
