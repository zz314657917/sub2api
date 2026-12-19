package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCodexVersionConstants_Consistency(t *testing.T) {
	require.Equal(t, "0.177.3", codexCLIVersion)
	require.Equal(t, openai.CodexDefaultOriginator+"/"+codexCLIVersion, codexCLIUserAgent)
	for _, descriptor := range [][]byte{openai.CodexGPT61TerraMetadata, openai.CodexGPT63AstraMetadata} {
		minimum := gjson.GetBytes(descriptor, "minimal_client_version").String()
		require.NotEmpty(t, minimum)
		require.GreaterOrEqual(t, CompareVersions(codexCLIVersion, minimum), 0, "minimum version %s", minimum)
	}
}
