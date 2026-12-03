package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/sysatom/lynx/pkg/pipeline"
)

func TestJSONError_IncludesStepIndex(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: jsonError})
	app.Get("/x", func(fiber.Ctx) error {
		return &pipeline.StepError{Index: 2, Name: "if-down", Msg: "condition when is required"}
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var payload struct {
		Error     string `json:"error"`
		StepIndex int    `json:"step_index"`
		StepName  string `json:"step_name"`
	}
	require.NoError(t, json.Unmarshal(body, &payload))
	require.Equal(t, "step if-down: condition when is required", payload.Error)
	require.Equal(t, 2, payload.StepIndex)
	require.Equal(t, "if-down", payload.StepName)
}

func TestNormalizePipelineRunStatus(t *testing.T) {
	require.Equal(t, pipeline.RunStatusOK, normalizePipelineRunStatus("ok"))
	require.Equal(t, pipeline.RunStatusFailed, normalizePipelineRunStatus("failed"))
	require.Equal(t, pipeline.RunStatusStopped, normalizePipelineRunStatus("stopped"))
	require.Equal(t, pipeline.RunStatus(""), normalizePipelineRunStatus("success"))
	require.Equal(t, pipeline.RunStatus(""), normalizePipelineRunStatus(""))
}
