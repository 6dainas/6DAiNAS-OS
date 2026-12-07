package service

import (
	"encoding/json"

	"github.com/IceWhaleTech/CasaOS-UserService/model"
	"gorm.io/gorm"
)

type EventService interface {
	CreateEvemt(m model.EventModel) (model.EventModel, error)
	GetEvents() (list []model.EventModel)
	GetEventByUUID(uuid string) (m model.EventModel)
	DeleteEvent(uuid string) error
	DeleteEventBySerial(serial string) error
}

type eventService struct {
	db *gorm.DB
}

func (e *eventService) CreateEvemt(m model.EventModel) (model.EventModel, error) {
	err := e.db.Create(&m).Error
	return m, err
}
func (e *eventService) GetEvents() (list []model.EventModel) {
	e.db.Find(&list)
	return
}
func (e *eventService) GetEventByUUID(uuid string) (m model.EventModel) {
	e.db.Where("uuid = ?", uuid).First(&m)
	return
}
func (e *eventService) DeleteEvent(uuid string) error {
	return e.db.Where("uuid = ?", uuid).Delete(&model.EventModel{}).Error
}
func (e *eventService) DeleteEventBySerial(serial string) error {
	list := []model.EventModel{}
	if err := e.db.Find(&list).Error; err != nil {
		return err
	}
	for _, v := range list {

		if v.SourceID == "local-storage" {
			properties := make(map[string]string)
			err := json.Unmarshal([]byte(v.Properties), &properties)
			if err != nil {
				continue
			}
			if properties["serial"] == serial {
				if err := e.db.Delete(&v).Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func NewEventService(db *gorm.DB) EventService {
	return &eventService{db: db}
}
