package event

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpstreamURL(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, source, typ, payload, want string
	}{
		{
			name:    "github issue uses issue html_url not user or api url",
			source:  "github",
			typ:     "github.issue.opened",
			payload: `{"issue":{"url":"https://api.github.com/repos/o/r/issues/1","html_url":"https://github.com/o/r/issues/1"},"sender":{"html_url":"https://github.com/octocat"}}`,
			want:    "https://github.com/o/r/issues/1",
		},
		{
			name:    "trello card permalink from shortLink",
			source:  "trello",
			typ:     "trello.card.created",
			payload: `{"action":{"data":{"card":{"shortLink":"AbCdEfGh","name":"Ship it"},"board":{"shortLink":"BdLink"}}}}`,
			want:    "https://trello.com/c/AbCdEfGh",
		},
		{
			name:    "trello board permalink when card missing",
			source:  "trello",
			typ:     "trello.board.renamed",
			payload: `{"action":{"data":{"board":{"shortLink":"BdLink","name":"Roadmap"}}}}`,
			want:    "https://trello.com/b/BdLink",
		},
		{
			name:    "slack message permalink from envelope",
			source:  "slack",
			typ:     "slack.message.posted",
			payload: `{"type":"event_callback","event_id":"Ev1","event":{"type":"message","channel":"C123","ts":"1360782804.083113"}}`,
			want:    "https://slack.com/archives/C123/p1360782804083113",
		},
		{
			name:    "slack reaction permalink from item",
			source:  "slack",
			typ:     "slack.reaction.added",
			payload: `{"type":"event_callback","event":{"type":"reaction_added","item":{"type":"message","channel":"C999","ts":"1360782400.498405"}}}`,
			want:    "https://slack.com/archives/C999/p1360782400498405",
		},
		{
			name:    "github pull request",
			source:  "github",
			typ:     "github.pull_request.opened",
			payload: `{"pull_request":{"html_url":"https://github.com/o/r/pull/2"},"repository":{"html_url":"https://github.com/o/r"}}`,
			want:    "https://github.com/o/r/pull/2",
		},
		{
			name:    "github push prefers compare",
			source:  "github",
			typ:     "github.repo.pushed",
			payload: `{"compare":"https://github.com/o/r/compare/aaa...bbb","repository":{"html_url":"https://github.com/o/r"}}`,
			want:    "https://github.com/o/r/compare/aaa...bbb",
		},
		{
			name:    "github release",
			source:  "github",
			typ:     "github.release.published",
			payload: `{"release":{"html_url":"https://github.com/o/r/releases/tag/v1"},"repository":{"html_url":"https://github.com/o/r"}}`,
			want:    "https://github.com/o/r/releases/tag/v1",
		},
		{
			name:    "gitea prefers html_url over api url",
			source:  "gitea",
			typ:     "gitea.issue.created",
			payload: `{"url":"https://git.example.com/api/v1/repos/o/r/issues/1","html_url":"https://git.example.com/o/r/issues/1"}`,
			want:    "https://git.example.com/o/r/issues/1",
		},
		{
			name:    "miniflux entry url",
			source:  "miniflux",
			typ:     "miniflux.entry.created",
			payload: `{"id":1,"url":"https://example.com/1","feed":{"feed_url":"https://example.com/feed.xml","site_url":"https://example.com"}}`,
			want:    "https://example.com/1",
		},
		{
			name:    "karakeep nested content url",
			source:  "karakeep",
			typ:     "karakeep.bookmark.created",
			payload: `{"id":"bm1","content":{"type":"link","url":"https://example.com/b"}}`,
			want:    "https://example.com/b",
		},
		{
			name:    "kanboard task url",
			source:  "kanboard",
			typ:     "kanboard.task.created",
			payload: `{"id":40,"url":"http://kanboard.example/?controller=TaskViewController&action=show&task_id=40"}`,
			want:    "http://kanboard.example/?controller=TaskViewController&action=show&task_id=40",
		},
		{
			name:    "grafana generatorURL",
			source:  "grafana",
			typ:     "grafana.alert.firing",
			payload: `{"fingerprint":"a1","generatorURL":"http://grafana.example/alerting/a1"}`,
			want:    "http://grafana.example/alerting/a1",
		},
		{
			name:    "drone compare link not avatar",
			source:  "drone",
			typ:     "drone.build.created",
			payload: `{"link":"https://github.com/o/r/compare/aaa...bbb","author_avatar":"http://www.gravatar.com/avatar/abc"}`,
			want:    "https://github.com/o/r/compare/aaa...bbb",
		},
		{
			name:    "shiori and metube top-level url",
			source:  "shiori",
			typ:     "shiori.bookmark.created",
			payload: `{"id":1,"url":"https://example.com/b"}`,
			want:    "https://example.com/b",
		},
		{
			name:    "rejects file url",
			source:  "komga",
			typ:     "komga.book.created",
			payload: `{"url":"file:///library/example/001.cbz"}`,
			want:    "",
		},
		{
			name:    "rejects api url when that is the only candidate",
			source:  "fireflyiii",
			typ:     "fireflyiii.transaction.created",
			payload: `{"links":{"self":"http://firefly.example/api/v1/transactions/52"}}`,
			want:    "",
		},
		{
			name:    "rejects javascript and relative urls",
			source:  "demo",
			typ:     "demo.ping",
			payload: `{"url":"javascript:alert(1)","html_url":"/local"}`,
			want:    "",
		},
		{
			name:    "empty or invalid payload",
			source:  "miniflux",
			typ:     "miniflux.entry.created",
			payload: `[]`,
			want:    "",
		},
		{
			name:    "no url in payload stays unlinked",
			source:  "memos",
			typ:     "memos.memo.created",
			payload: `{"id":9,"content":"hello"}`,
			want:    "",
		},
		{
			name:    "custom exporter may set html_url",
			source:  "custom-exporter",
			typ:     "custom.item.created",
			payload: `{"html_url":"https://example.com/items/3"}`,
			want:    "https://example.com/items/3",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, UpstreamURL(tc.source, tc.typ, []byte(tc.payload)))
		})
	}
	require.Empty(t, UpstreamURL("miniflux", "miniflux.entry.created", nil))
}
