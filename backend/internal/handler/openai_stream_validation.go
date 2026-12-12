package handler

import "github.com/tidwall/gjson"

const invalidStreamFieldTypeMessage = "stream 字段类型错误，请填写布尔值 true 或 false"

func parseOpenAICompatibleStream(body []byte) (bool, bool) {
	streamResult := gjson.GetBytes(body, "stream")
	if streamResult.Exists() && streamResult.Type != gjson.True && streamResult.Type != gjson.False {
		return false, false
	}
	return streamResult.Bool(), true
}
