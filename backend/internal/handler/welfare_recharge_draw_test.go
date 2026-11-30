package handler

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestWelfareRechargeDrawMinimumJSON(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  float64
	}{{`{}`, 500}, {`{"minimum_net_recharge":300}`, 300}, {`{"minimum_net_recharge":800.01}`, 800.01}} {
		var req struct {
			service.WelfareRechargeDrawParams
			Minimum json.RawMessage `json:"minimum_net_recharge"`
		}
		require.NoError(t, json.Unmarshal([]byte(tc.input), &req))
		minimum, err := parseRechargeDrawMinimum(req.Minimum)
		require.NoError(t, err)
		require.Equal(t, tc.want, minimum)
	}
	for _, value := range []string{`null`, `0`, `-1`, `"300"`, `true`, `300.001`, `300.00000000000000001`, `1000000000.01`} {
		_, err := parseRechargeDrawMinimum(json.RawMessage(value))
		require.ErrorIs(t, err, service.ErrWelfareDrawInvalid, value)
	}
}
