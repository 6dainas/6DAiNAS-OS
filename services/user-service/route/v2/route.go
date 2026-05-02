package v2

import codegen "github.com/iampmpksamy/6dainas-os/services/user-service/codegen/user_service"

type UserService struct{}

func NewUserService() codegen.ServerInterface {
	return &UserService{}
}
