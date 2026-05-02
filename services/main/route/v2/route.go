package v2

import (
	"github.com/iampmpksamy/6dainas-os/services/main/codegen"
	"github.com/iampmpksamy/6dainas-os/services/main/service"
)

type CasaOS struct {
	fileUploadService *service.FileUploadService
}

func NewCasaOS() codegen.ServerInterface {
	return &CasaOS{
		fileUploadService: service.NewFileUploadService(),
	}
}
