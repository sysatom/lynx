package pages

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sysatom/lynx/pkg/pipeline"
)

func TestPipelinesPage_ShowsEmptyStateWhenNoPipelines(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, PipelinesPage(PipelinesPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No pipelines yet")
	require.Contains(t, html, `id="create-pipeline-dialog"`)
	require.Contains(t, html, "/static/js/pipelines.js")
	require.Contains(t, html, `href="/app/pipeline-dlq"`)
	require.Contains(t, html, "Dead letters")
	require.Contains(t, html, "Run step sequences automatically when matching events arrive.")
}

func TestPipelinesPage_RendersRunStatsActionsAndLastRun(t *testing.T) {
	lastRun := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	page := PipelinesPage(PipelinesPageData{
		TotalPipelines: 1, Summary: RunSummary{Total: 4, Successful: 3, Failed: 1},
		Rows: []PipelineRow{{
			Name: "disk-full", Enabled: true, TriggerType: "docker.health", Steps: 2,
			Runs: 4, FailedRuns: 1, LastRunAt: &lastRun, LastRunStatus: pipeline.RunStatusFailed,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Total pipelines")
	require.Contains(t, html, "Successful runs")
	require.Contains(t, html, `href="/app/pipelines/disk-full"`)
	require.Contains(t, html, `href="/app/pipelines/disk-full/runs"`)
	require.Contains(t, html, "Pause")
	require.Contains(t, html, "Delete")
	require.Contains(t, html, `class="row-menu"`)
	require.Contains(t, html, `aria-label="More actions for disk-full"`)
	require.Contains(t, html, `class="last-run"`)
	require.Contains(t, html, `data-local="relative"`)
	require.Contains(t, html, `class="badge badge-error"`)
	require.Contains(t, html, "1 failed")
	require.Contains(t, html, `class="stat-grid pipelines-stats"`)
	require.Contains(t, html, "Run step sequences automatically when matching events arrive.")
	require.NotContains(t, html, `class="btn btn-ghost" href="/app/pipeline-dlq"`)
	require.Contains(t, html, `class="btn" href="/app/pipeline-dlq"`)
}

func TestPipelinesPage_ShowsMutedNeverWhenNoLastRun(t *testing.T) {
	var buf bytes.Buffer
	page := PipelinesPage(PipelinesPageData{
		TotalPipelines: 1,
		Rows:           []PipelineRow{{Name: "new-pipe", Enabled: false}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `class="last-run-never"`)
	require.Contains(t, html, "Never")
	require.Contains(t, html, "Resume")
}

func TestPipelineEditorPage_RendersTriggerStepsAndCodeView(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true, TriggerType: "docker.health",
		DefinitionJSON: `{"name":"disk-full"}`,
		Steps: []PipelineStepView{{
			Name: "notify-me", Action: pipeline.ActionNotify, NotifyTitle: "{{ .title }}",
			ConfigJSON: `{"title":"{{ .title }}"}`,
		}, {
			Name: "call-hook", Action: pipeline.ActionHTTPRequest, HTTPMethod: "POST",
			HTTPURL: "https://example.com/hook", ConfigJSON: `{"url":"https://example.com/hook"}`,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-editor"`)
	require.Contains(t, html, `id="pipeline-trigger-type"`)
	require.Contains(t, html, `id="pipeline-trigger-severity"`)
	require.Contains(t, html, `value="docker.health"`)
	require.Contains(t, html, `id="pipeline-enabled"`)
	require.Contains(t, html, `href="/app/pipelines" onclick="return lynxGoBack(event)"`)
	require.Contains(t, html, "Back to pipelines")
	require.Contains(t, html, "notify-me")
	require.Contains(t, html, "call-hook")
	require.Contains(t, html, `id="pipeline-code"`)
	require.Contains(t, html, `class="pipeline-step-wrap"`)
	require.Contains(t, html, `class="step-connector"`)
	require.Contains(t, html, `class="step-connector step-connector-end"`)
	require.Contains(t, html, `class="step-connector-arrow"`)
	require.Contains(t, html, `id="pipeline-step-template"`)
	require.Contains(t, html, "Run history")
	require.Contains(t, html, "/static/js/pipelines.js")
}

func TestPipelineEditorPage_RendersVariablePickerWithPresetVariables(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true,
		Steps: []PipelineStepView{{
			Name: "notify-me", Action: pipeline.ActionNotify, ConfigJSON: "{}",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-variable-dialog"`)
	require.Contains(t, html, `onclick="lynxOpenVariablePicker(this)"`)
	require.Contains(t, html, "{{ .title }}")
	require.Contains(t, html, "{{ .raw_event.ExternalID }}")
	require.Contains(t, html, "{{ .payload.field }}")
	require.Contains(t, html, "{{ .vars.name }}")
	require.Contains(t, html, "{{ .icon }}")
	require.Contains(t, html, `option value="set"`)
	require.Contains(t, html, `option value="condition"`)
	require.Contains(t, html, `option value="stop"`)
	require.Contains(t, html, "step-set-fields")
	require.Contains(t, html, "step-condition-fields")
	require.Contains(t, html, "step-stop-fields")
	require.Contains(t, html, `id="pipeline-variable-custom-path"`)
	require.Contains(t, html, `oninput="lynxFilterVariables(this)"`)
}

func TestPipelineRunsPage_RendersSummaryAndRunError(t *testing.T) {
	finished := time.Date(2026, 12, 2, 3, 4, 6, 0, time.UTC)
	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{
		Name: "disk-full", Summary: RunSummary{Total: 2, Successful: 1, Failed: 1},
		Rows: []PipelineRunRow{{
			ID: "re1:disk-full", Pipeline: "disk-full", RawEventID: "re1", EventID: "ev-1",
			Status: pipeline.RunStatusFailed,
			Error:  "step notify-me: boom", CreatedAt: finished.Add(-time.Second), FinishedAt: &finished,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `href="/app/pipelines" onclick="return lynxGoBack(event)"`)
	require.Contains(t, html, "Run history")
	require.Contains(t, html, "Total runs")
	require.Contains(t, html, "step notify-me: boom")
	require.Contains(t, html, `class="badge badge-error"`)
	require.Contains(t, html, `href="/app/pipelines/disk-full"`)
	require.Contains(t, html, `id="pipeline-runs-tbody"`)
	require.Contains(t, html, `href="/app/events/ev-1"`)
	require.Contains(t, html, "Retry with current definition")
	require.Contains(t, html, `name="status"`)
	require.Contains(t, html, `id="pipeline-runs-status"`)
}

func TestPipelineRunsPage_ShowsLoadMoreWithCursorWhenFullPage(t *testing.T) {
	created := time.Date(2026, 12, 2, 3, 4, 5, 0, time.UTC)
	rows := []PipelineRunRow{{
		ID: "re1:disk-full", RawEventID: "re1", Status: pipeline.RunStatusOK, CreatedAt: created,
	}}
	next, hasMore := NextCursorFromRunRows("disk-full", rows, 1, "")
	require.True(t, hasMore)
	require.Contains(t, next, "/app/pipelines/disk-full/runs/rows?")
	require.Contains(t, next, "cursor_id=re1%3Adisk-full")

	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{
		Name: "disk-full", Rows: rows, NextCursor: next, HasMore: true,
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-runs-load-more"`)
	require.Contains(t, html, `hx-target="#pipeline-runs-tbody"`)
}

func TestPipelineEditorPage_MarksAdvancedAndVisualFieldsForLastEditWins(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true,
		Steps: []PipelineStepView{{
			Name: "notify-me", Action: pipeline.ActionNotify, ConfigJSON: "{}",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `data-edited="false"`)
	require.Contains(t, html, `oninput="this.dataset.edited = 'true'"`)
	require.Contains(t, html, `oninput="lynxMarkStepVisualEdited(this)"`)
	require.Contains(t, html, "unless you edited this JSON last")
}

func TestPipelineRunsPage_ShowsEmptyStateWhenNoRuns(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, PipelineRunsPage(PipelineRunsPageData{Name: "disk-full"}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No runs yet")
	require.Contains(t, html, "Enable this pipeline")
	require.Contains(t, html, "whose type matches the trigger")
}

func TestPipelineDLQPage_ShowsEmptyState(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, PipelineDLQPage(PipelineDLQPageData{}).Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No dead letters")
	require.Contains(t, html, "lynx.pipeline_dlq")
	require.Contains(t, html, `href="/app/pipelines" onclick="return lynxGoBack(event)"`)
	require.Contains(t, html, "no message-count cap")
}

func TestPipelineDLQPage_RendersEntriesAndRunsLink(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineDLQPage(PipelineDLQPageData{
		Depth: 1,
		Rows: []PipelineDLQRow{{
			ID: "1733126400000-0", Pipeline: "disk-full", RawEventID: "re-1", EventID: "ev-9",
			Error: "webhook 502", Time: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Waiting")
	require.Contains(t, html, "1 of 1 waiting")
	require.Contains(t, html, "disk-full")
	require.Contains(t, html, `href="/app/pipelines/disk-full/runs"`)
	require.Contains(t, html, "re-1")
	require.Contains(t, html, `href="/app/events/ev-9"`)
	require.Contains(t, html, "webhook 502")
	require.Contains(t, html, "lynxRetryDLQ")
	require.Contains(t, html, "lynxDeleteDLQ")
	require.Contains(t, html, "lynxRetryDLQBatch")
	require.Contains(t, html, "lynxDeleteDLQBatch")
	require.Contains(t, html, "Retry page")
	require.Contains(t, html, "Discard all")
	require.Contains(t, html, "/static/js/pipelines.js")
}

func TestPipelineDLQPage_ShowsLoadMoreWithCursor(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineDLQPage(PipelineDLQPageData{
		Depth: 51, HasMore: true, NextCursor: PipelineDLQRowsURL("1733126400000-0", ""),
		Rows: []PipelineDLQRow{{ID: "1733126400000-0", Pipeline: "p", Error: "e"}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "Load more")
	require.Contains(t, html, "/app/pipeline-dlq/rows?cursor=1733126400000-0")
}

func TestPipelineRunsPage_StatusFilterAndMissingEvent(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{
		Name: "disk-full", Status: pipeline.RunStatusFailed,
		Rows: []PipelineRunRow{{
			ID: "re2:disk-full", Pipeline: "disk-full", RawEventID: "re2",
			Status: pipeline.RunStatusFailed,
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `<option value="failed" selected>`)
	require.Contains(t, html, `href="/app/pipelines/disk-full"`)
	require.Contains(t, html, `>re2</code>`)
	require.NotContains(t, html, "/app/events/")
	require.Contains(t, html, "Retry with current definition")
}

func TestPipelineRunsPage_ShowsNoMatchStateWhenFilteredAndEmpty(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineRunsPage(PipelineRunsPageData{Name: "disk-full", Status: pipeline.RunStatusOK, Summary: RunSummary{Total: 3, Failed: 3}})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, "No runs match this status")
	require.NotContains(t, html, "No runs yet")
}

func TestPipelineEditorPage_RendersTryRunControls(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineEditorPage(PipelineEditorData{
		Name: "disk-full", Enabled: true, TriggerType: "docker.health",
		RecentEvents: []PipelineTryEvent{{
			EventID: "ev-1", RawEventID: "re-1", Title: "Disk full", Type: "docker.health", Source: "docker",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, `id="pipeline-trigger-cooldown"`)
	require.Contains(t, html, `id="pipeline-trigger-cooldown-seconds"`)
	require.Contains(t, html, `id="pipeline-try-event"`)
	require.Contains(t, html, `value="re-1"`)
	require.Contains(t, html, `id="pipeline-try-payload"`)
	require.Contains(t, html, `id="pipeline-try-deliver"`)
	require.Contains(t, html, "Live delivery")
	require.Contains(t, html, "lynxTryPipeline")
}

func TestPipelineDLQPage_LeavesRawEventUnlinkedWhenEventMissing(t *testing.T) {
	var buf bytes.Buffer
	page := PipelineDLQPage(PipelineDLQPageData{
		Depth: 1,
		Rows: []PipelineDLQRow{{
			ID: "1-0", Pipeline: "disk-full", RawEventID: "re-gone",
		}},
	})
	require.NoError(t, page.Render(context.Background(), &buf))
	html := buf.String()
	require.Contains(t, html, ">re-gone</code>")
	require.NotContains(t, html, "/app/events/")
	require.Contains(t, html, `href="/app/pipelines/disk-full/runs"`)
}

func TestSummarizeDLQError(t *testing.T) {
	require.Equal(t, "webhook 502", SummarizeDLQError("webhook 502"))
	require.Equal(t, "connection refused", SummarizeDLQError("connection refused\n<html>big dump</html>"))
	long := strings.Repeat("e", 200)
	sum := SummarizeDLQError(long)
	require.True(t, strings.HasSuffix(sum, "..."))
	require.LessOrEqual(t, len(sum), 140)
}

func TestPipelineDLQCountHint(t *testing.T) {
	require.Equal(t, "No dead letters waiting.", PipelineDLQCountHint(PipelineDLQPageData{}))
	require.Equal(t, "Showing 2 of 10 waiting.", PipelineDLQCountHint(PipelineDLQPageData{
		Depth: 10, Rows: []PipelineDLQRow{{}, {}},
	}))
	require.Contains(t, PipelineDLQCountHint(PipelineDLQPageData{
		Depth: 10, Matched: 3, Pipeline: "disk-full", Rows: []PipelineDLQRow{{}},
	}), "matching disk-full")
}

func TestPipelineRunStatusLabel_Suppressed(t *testing.T) {
	require.Equal(t, "Suppressed", PipelineRunStatusLabel(pipeline.RunStatusSuppressed))
	require.Equal(t, "badge badge-muted", PipelineRunStatusClass(pipeline.RunStatusSuppressed))
	require.False(t, IsFailedRunStatus(pipeline.RunStatusSuppressed))
}

func TestPipelineRetryAttemptsAttr(t *testing.T) {
	require.Equal(t, "3", PipelineRetryAttemptsAttr(0))
	require.Equal(t, "3", PipelineRetryAttemptsAttr(-1))
	require.Equal(t, "5", PipelineRetryAttemptsAttr(5))
}
