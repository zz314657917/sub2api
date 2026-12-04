package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var codexSelectedPageName = regexp.MustCompile(`^codex_apps_selected_page_part_([1-9][0-9]*)_of_([1-9][0-9]*)$`)

var codexContextTagName = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)

// Codex sends external agent context as standalone outputs, not results of a model call.
// Keep their contents as untrusted user text, including when replaying history.
func normalizeCodexPageContext(body []byte) ([]byte, bool) {
	if !bytes.Contains(body, []byte(`\u`)) && (!bytes.Contains(body, []byte("function_call_output")) || !bytes.Contains(body, []byte("agent"))) {
		return body, false
	}
	if !hasUniqueJSONMembers(body) {
		return body, false
	}
	var request map[string]json.RawMessage
	if json.Unmarshal(body, &request) != nil {
		return body, false
	}
	var input []json.RawMessage
	if json.Unmarshal(request["input"], &input) != nil {
		return body, false
	}
	changed := false
	for i, raw := range input {
		var item map[string]json.RawMessage
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		readString := func(key string) string {
			var value string
			_ = json.Unmarshal(item[key], &value)
			return value
		}
		if readString("type") != "function_call_output" || readString("namespace") != "agent" {
			continue
		}
		if callID, exists := item["call_id"]; exists {
			var value string
			if bytes.Equal(bytes.TrimSpace(callID), []byte("null")) || json.Unmarshal(callID, &value) != nil || strings.TrimSpace(value) != "" {
				continue
			}
		}
		var output *string
		if json.Unmarshal(item["output"], &output) != nil || output == nil {
			continue
		}
		text, ok := codexAgentContextText(readString("name"), *output)
		if !ok {
			continue
		}
		encoded, err := json.Marshal(map[string]any{
			"type": "message", "role": "user",
			"content": []map[string]string{{
				"type": "input_text",
				"text": text,
			}},
		})
		if err != nil {
			return body, false
		}
		input[i] = encoded
		changed = true
	}
	if !changed {
		return body, false
	}
	encodedInput, err := json.Marshal(input)
	if err != nil {
		return body, false
	}
	request["input"] = encodedInput
	encoded, err := json.Marshal(request)
	if err != nil {
		return body, false
	}
	return encoded, true
}

func codexAgentContextText(name, output string) (string, bool) {
	switch {
	case name == "codex_apps_open_page" || codexSelectedPageName.MatchString(name):
		if !validCodexPageContext(name, output) {
			return "", false
		}
		output = "\n" + output + "\n"
	case name == "browser_info" || name == "browser_tabs" || name == "terminal_info" || name == "goal_objective" || name == "untrusted_context" || name == "ide_context":
		if strings.TrimSpace(output) == "" {
			return "", false
		}
	case name == "proposed_plan" && output == "":
		return "", false
	case !codexContextTagName.MatchString(name):
		name = "agent_context"
	}
	return "<external_" + name + ">" + output + "</external_" + name + ">", true
}

func validCodexPageContext(name, output string) bool {
	if name == "codex_apps_open_page" {
		return validCodexPageSnapshot(output)
	}
	parts := codexSelectedPageName.FindStringSubmatch(name)
	if len(parts) != 3 {
		return false
	}
	part, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	total, err := strconv.Atoi(parts[2])
	if err != nil || part > total {
		return false
	}
	header, snapshot, ok := strings.Cut(output, "\n")
	if !ok || strings.TrimSuffix(header, "\r") != fmt.Sprintf("Companion Page snapshot part %d of %d:", part, total) || strings.TrimSpace(snapshot) == "" {
		return false
	}
	return total > 1 || validCodexPageSnapshot(snapshot)
}

func validCodexPageSnapshot(text string) bool {
	if !hasUniqueJSONMembers([]byte(text)) {
		return false
	}
	var snapshot map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &snapshot) != nil {
		return false
	}
	id, exists := snapshot["page_id"]
	if !exists {
		return false
	}
	if bytes.Equal(bytes.TrimSpace(id), []byte("null")) {
		return true
	}
	var value string
	return json.Unmarshal(id, &value) == nil && strings.TrimSpace(value) != ""
}
