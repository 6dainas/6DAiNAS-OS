package service

import (
	"path/filepath"
	"sync"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/pkg/recyclebin"
	"github.com/IceWhaleTech/CasaOS/pkg/sambashare"
	"go.uber.org/zap"
)

// RecycleBin holds the files deleted over the network from shared folders (#203).
var RecycleBin = sync.OnceValue(func() *recyclebin.Bin {
	return recyclebin.New(filepath.Join(config.AppInfo.DBPath, "samba", "recycle-bin.json"), func() []string {
		folders := []string{}
		for _, share := range MyService.Shares().GetSharesList() {
			folders = append(folders, share.Path)
		}
		return folders
	})
})

// PurgeRecycleBin removes files that have been in the bin longer than the
// retention time.
func PurgeRecycleBin() {
	removed, err := RecycleBin().Purge()
	if err != nil {
		logger.Error("failed to clear old files from the recycle bin", zap.Error(err))
	}
	if removed > 0 {
		logger.Info("removed old files from the recycle bin", zap.Int("files", removed))
	}
}

func rememberRecycleBins(shares []sambashare.Share) {
	folders := make([]string, 0, len(shares))
	for _, share := range shares {
		folders = append(folders, share.Path)
	}
	if err := RecycleBin().Remember(folders); err != nil {
		logger.Error("failed to save the recycle bin folders", zap.Error(err))
	}
}
