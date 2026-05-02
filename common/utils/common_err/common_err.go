package common_err

const (
	SUCCESS                       = 0
	CLIENT_ERROR                  = 400
	INVALID_PARAMS                = 401
	NOT_FOUND                     = 404
	SERVER_ERROR                  = 500
	SERVICE_ERROR                 = 501
	SERVICE_NOT_RUNNING           = 10000
	USER_NOT_EXIST                = 10001
	USER_EXIST                    = 10002
	PWD_IS_TOO_SIMPLE             = 10003
	KEY_NOT_EXIST                 = 10004
	FILE_DOES_NOT_EXIST           = 10005
	FILE_READ_ERROR               = 10006
	FILE_OR_DIR_EXISTS            = 10007
	DIR_ALREADY_EXISTS            = 10008
	PORT_IS_OCCUPIED              = 10009
	TOO_MANY_LOGIN_REQUESTS       = 10010
	USER_NOT_EXIST_OR_PWD_INVALID = 10011
	DEVICE_NOT_EXIST              = 10012
	ERROR_APP_NAME_EXIST          = 10013
	FILE_ALREADY_EXISTS           = 10014
	FILE_DELETE_ERROR             = 10015
	DIR_NOT_EXISTS                = 10016
	INSUFFICIENT_PERMISSIONS      = 10017
	NOT_IMAGE                     = 10018
	IMAGE_TOO_LARGE               = 10019
	SOURCE_DES_SAME               = 10020
	MOUNTED_DIRECTORIES           = 10021
	SHARE_ALREADY_EXISTS          = 10022
	SHARE_NAME_ALREADY_EXISTS     = 10023
	RECORD_NOT_EXIST              = 10024
	RECORD_ALREADY_EXIST          = 10025
	PWD_INVALID_OLD               = 10026
	VERIFICATION_FAILURE          = 10027
	TOO_MANY_REQUEST              = 10028
	CHARACTER_LIMIT               = 10029
)

var msgMap = map[int]string{
	SUCCESS:                       "Success",
	CLIENT_ERROR:                  "Client error",
	INVALID_PARAMS:                "Invalid parameters",
	NOT_FOUND:                     "Not found",
	SERVER_ERROR:                  "Server error",
	SERVICE_ERROR:                 "Service error",
	SERVICE_NOT_RUNNING:           "Service is not running",
	USER_NOT_EXIST:                "User does not exist",
	USER_EXIST:                    "User already exists",
	PWD_IS_TOO_SIMPLE:             "Password is too simple",
	KEY_NOT_EXIST:                 "Key does not exist",
	FILE_DOES_NOT_EXIST:           "File does not exist",
	FILE_READ_ERROR:               "File read error",
	FILE_OR_DIR_EXISTS:            "File or directory already exists",
	DIR_ALREADY_EXISTS:            "Directory already exists",
	PORT_IS_OCCUPIED:              "Port is occupied",
	TOO_MANY_LOGIN_REQUESTS:       "Too many login requests",
	USER_NOT_EXIST_OR_PWD_INVALID: "User does not exist or password is invalid",
	DEVICE_NOT_EXIST:              "Device does not exist",
	ERROR_APP_NAME_EXIST:          "App name already exists",
	FILE_ALREADY_EXISTS:           "File already exists",
	FILE_DELETE_ERROR:             "File delete error",
	DIR_NOT_EXISTS:                "Directory does not exist",
	INSUFFICIENT_PERMISSIONS:      "Insufficient permissions",
	NOT_IMAGE:                     "Not an image file",
	IMAGE_TOO_LARGE:               "Image file is too large",
	SOURCE_DES_SAME:               "Source and destination are the same",
	MOUNTED_DIRECTORIES:           "Path is a mounted directory",
	SHARE_ALREADY_EXISTS:          "Share already exists",
	SHARE_NAME_ALREADY_EXISTS:     "Share name already exists",
	RECORD_NOT_EXIST:              "Record does not exist",
	RECORD_ALREADY_EXIST:          "Record already exists",
	PWD_INVALID_OLD:               "Old password is invalid",
	VERIFICATION_FAILURE:          "Verification failed",
	TOO_MANY_REQUEST:              "Too many requests",
	CHARACTER_LIMIT:               "Character limit exceeded",
}

// GetMsg returns the human-readable message for an error code.
func GetMsg(code int) string {
	if msg, ok := msgMap[code]; ok {
		return msg
	}
	return "Unknown error"
}