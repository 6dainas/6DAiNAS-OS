package config

import "strings"

// legacyDefaultAppStores are the stores earlier releases put into
// app-management.conf on their own: the sample config shipped the first two
// and every run of update.sh replaced the whole list with the third. None was
// chosen by the user, all are third-party catalogs whose apps install as
// root-equivalent containers, and they were fetched with a downloader that
// accepted any URL (#14). Releases now ship the project's own reviewed
// catalog as the default store instead.
var legacyDefaultAppStores = []string{
	"https://cdn.jsdelivr.net/gh/IceWhaleTech/CasaOS-AppStore@gh-pages/store/main.zip",
	"https://github.com/bigbeartechworld/big-bear-casaos/archive/refs/heads/master.zip",
	"https://github.com/IceWhaleTech/_appstore/archive/refs/heads/main.zip",
}

// RemoveLegacyDefaultAppStores drops legacyDefaultAppStores from the store
// list. It runs once per installation (recorded in the config file), so a
// store the user adds back afterwards is kept. It returns the removed URLs.
func RemoveLegacyDefaultAppStores() ([]string, error) {
	if ServerInfo.LegacyAppStoresRemoved {
		return nil, nil
	}

	kept := []string{}
	removed := []string{}
	for _, storeURL := range ServerInfo.AppStoreList {
		if isLegacyDefaultAppStore(storeURL) {
			removed = append(removed, storeURL)
			continue
		}
		if strings.TrimSpace(storeURL) != "" {
			kept = append(kept, storeURL)
		}
	}

	ServerInfo.AppStoreList = kept
	ServerInfo.LegacyAppStoresRemoved = true
	return removed, SaveSetup()
}

func isLegacyDefaultAppStore(storeURL string) bool {
	for _, legacy := range legacyDefaultAppStores {
		if strings.EqualFold(strings.TrimSpace(storeURL), legacy) {
			return true
		}
	}
	return false
}
