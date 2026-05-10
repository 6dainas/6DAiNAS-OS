package service

import (
	"regexp"
	"strings"

	"github.com/iampmpksamy/6dainas-os/common/utils"
	"gopkg.in/yaml.v3"
)

var nonAlphaNumeric = regexp.MustCompile(`[^a-z0-9]+`)

func Standardize(text string) string {
	if text == "" {
		return "unknown"
	}

	result := strings.ToLower(text)

	// Replace any non-alphanumeric characters with a single hyphen
	result = nonAlphaNumeric.ReplaceAllString(result, "-")

	for strings.Contains(result, "--") {
		result = strings.Replace(result, "--", "-", -1)
	}

	// Remove any leading or trailing hyphens
	result = strings.Trim(result, "-")

	return result
}

func GenerateYAMLFromComposeApp(compose ComposeApp) ([]byte, error) {
	// to duplicate Specify Chars
	for _, service := range compose.Services {
		// it should duplicate all values that contains $. But for now, we only duplicate the env values
		for key, value := range service.Environment {
			if strings.ContainsAny(*value, "$") {
				service.Environment[key] = utils.Ptr(strings.Replace(*value, "$", "$$", -1))
			}
		}
	}

	// yaml.Marshal on a compose-go types.Project strips:
	//   - the top-level name: field   (yaml:"-" tag on types.Project.Name)
	//   - all extension blocks        (x-casaos, x-6dainas)
	//
	// Without reinsertion the resulting YAML is anonymous and metadata-less.
	// Any file written from this output (settings update, rollback backup) will
	// cause apps to disappear from the dashboard and Custom Install to show blank.
	raw, err := yaml.Marshal(compose)
	if err != nil {
		return nil, err
	}

	return reinjectNameAndExtensions(raw, compose.Name, compose.Extensions), nil
}
