package model

type OnboardingDBModel struct {
	UserID     int    `gorm:"primaryKey;column:user_id" json:"user_id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Profession string `json:"profession"`
	Experience string `json:"experience"`
	Source     string `json:"source"`
	Usage      string `json:"usage"`
	Payment    string `json:"payment"`
	Feature    string `json:"feature"`
}

func (o *OnboardingDBModel) TableName() string {
	return "onboarding"
}
