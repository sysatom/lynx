package server

import (
	"context"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func TestParseMCPTriggerPipelineArgs(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		wantRawID string
		wantName  string
		wantErr   string
	}{
		{name: "requires raw event id", raw: `{"name":"p"}`, wantErr: "raw_event_id required"},
		{name: "requires pipeline name", raw: `{"raw_event_id":"re1"}`, wantRawID: "re1", wantErr: "pipeline name required"},
		{name: "accepts name", raw: `{"raw_event_id":"re1","name":"alpha"}`, wantRawID: "re1", wantName: "alpha"},
		{name: "accepts pipeline alias", raw: `{"raw_event_id":"re1","pipeline":"alpha"}`, wantRawID: "re1", wantName: "alpha"},
		{name: "accepts id as name alias", raw: `{"raw_event_id":"re1","id":"alpha"}`, wantRawID: "re1", wantName: "alpha"},
		{name: "name wins over aliases", raw: `{"raw_event_id":"re1","name":"alpha","id":"other"}`, wantRawID: "re1", wantName: "alpha"},
		{name: "invalid json", raw: `"nope"`, wantErr: "arguments must be a JSON object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rawID, name, errMsg := parseMCPTriggerPipelineArgs([]byte(tc.raw))
			require.Equal(t, tc.wantErr, errMsg)
			require.Equal(t, tc.wantRawID, rawID)
			require.Equal(t, tc.wantName, name)
		})
	}
}

func TestMCPTriggerPipelineTool_RequiresName(t *testing.T) {
	a := &App{}
	res, err := a.mcpTriggerPipelineTool(context.Background(), &mcpsdk.CallToolRequest{
		Params: &mcpsdk.CallToolParamsRaw{Arguments: []byte(`{"raw_event_id":"re1"}`)},
	})
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.Contains(t, res.Content[0].(*mcpsdk.TextContent).Text, "pipeline name required")
}
