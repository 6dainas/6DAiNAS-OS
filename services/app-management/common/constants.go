package common

var AppManagementVersion = "0.6.0-beta.11"

const (
	AppManagementServiceName = "app-management"

	AppsDirectoryName = "Apps"

	ComposeAppAuthorCasaOSTeam = "CasaOS Team"

	ComposeExtensionNameXCasaOS                = "x-casaos"
	ComposeExtensionPropertyNameStoreAppID     = "store_app_id"
	ComposeExtensionPropertyNameTitle          = "title"
	ComposeExtensionPropertyNameIsUncontrolled = "is_uncontrolled"

	ComposeYAMLFileName = "docker-compose.yml"

	ContainerLabelV1AppStoreID = "io.casaos.v1.app.store.id"

	DefaultCategoryFont = "grid"
	DefaultLanguage     = "en_us"
	// DefaultPassword backs $DefaultPassword for third-party stores' compose
	// files: it is the same on every NAS. The project catalog must use
	// ${AppSecret_<name>} instead (scripts/validate-catalog.mjs, #15).
	DefaultPassword = "casaos"
	DefaultPGID     = "1000"
	DefaultPUID     = "1000"
	DefaultUserName = "admin"

	Localhost           = "127.0.0.1"
	MIMEApplicationYAML = "application/yaml"

	CategoryListFileName  = "category-list.json"
	RecommendListFileName = "recommend-list.json"
)

// the tags can add more. like "latest", "stable", "edge", "beta", "alpha"
var NeedCheckDigestTags = []string{"latest"}
