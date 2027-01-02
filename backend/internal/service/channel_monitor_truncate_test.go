//go:build unit

package service

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

// message 入库前按字节截断。切点落在多字节字符中间会得到非法 UTF-8，
// PostgreSQL 拒绝写入，这一轮检测的历史记录就丢了。
func TestChannelMonitorTruncationKeepsValidUTF8(t *testing.T) {
	// 281 = 93*3 + 2：切点落在第 94 个「中」内部。
	require.Equal(t,
		strings.Repeat("中", 93)+"...(body truncated)",
		truncateForErrorBody(strings.Repeat("中", 200)))

	// 486 = 1 + 161*3 + 2：切点落在第 162 个「中」内部。
	msg := truncateMessage("x" + strings.Repeat("中", 200))
	require.Equal(t, "x"+strings.Repeat("中", 161)+"...(truncated)", msg)
	require.LessOrEqual(t, len(msg), monitorMessageMaxBytes)

	// 纯 ASCII 与未超限的内容保持原样。
	require.Equal(t, strings.Repeat("a", 281)+"...(body truncated)", truncateForErrorBody(strings.Repeat("a", 400)))
	require.Equal(t, strings.Repeat("a", 486)+"...(truncated)", truncateMessage(strings.Repeat("a", 600)))
	require.Equal(t, "上游不可用", truncateMessage("上游不可用"))
}

func TestRunCheckForModel_UpstreamErrorMessageStaysValidUTF8(t *testing.T) {
	h := &openAICaptureHandler{
		status:      http.StatusServiceUnavailable,
		rawResponse: `{"error":{"message":"` + strings.Repeat("无可用渠道", 60) + `"}}`,
	}
	endpoint := setupFakeOpenAI(t, h)

	res := runCheckForModel(context.Background(), MonitorProviderOpenAI, endpoint, "sk-openai", "gpt-test", nil)

	require.Equal(t, MonitorStatusError, res.Status)
	require.Contains(t, res.Message, "upstream HTTP 503")
	require.True(t, utf8.ValidString(res.Message), "message must be valid UTF-8 to be stored, got %q", res.Message)
	require.LessOrEqual(t, len(res.Message), monitorMessageMaxBytes)
}
