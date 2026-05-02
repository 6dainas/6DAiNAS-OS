package model

type Route struct {
	Path   string `json:"path"`
	Target string `json:"target"`
}

type Result struct {
	Success int         `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type ChangePortRequest struct {
	Port string `json:"port"`
}
