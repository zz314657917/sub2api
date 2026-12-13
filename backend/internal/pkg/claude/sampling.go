package claude

import "strings"

var temperatureRejectingFamilies = []string{
	"claude-opus-4-7",
	"claude-opus-4-8",
}

func RejectsTemperature(model string) bool {
	id := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(id, '/'); slash >= 0 {
		id = id[slash+1:]
	}
	for _, prefix := range []string{"us.", "eu.", "apac.", "jp.", "au.", "us-gov.", "global."} {
		id = strings.TrimPrefix(id, prefix)
	}
	id = strings.TrimSuffix(strings.TrimPrefix(id, "anthropic."), "-thinking")
	if n := len(id); n > 9 && (id[n-9] == '-' || id[n-9] == '@') && strings.Trim(id[n-8:], "0123456789") == "" {
		id = id[:n-9]
	}
	switch id {
	case "claude-opus-5-5", "claude-opus-5.5", "claude-fable-5-2", "claude-mythos-5-2":
		return true
	}
	for _, family := range temperatureRejectingFamilies {
		if id == family || strings.HasPrefix(id, family+"-") {
			return true
		}
	}
	return false
}
