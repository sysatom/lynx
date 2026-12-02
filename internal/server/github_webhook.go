package server

import (
	"fmt"
	"strings"
)

// githubWebhookEvent maps a webhook delivery to a three-segment type
// and a native external ID, so a future GitHub poll deduplicates
// against webhook deliveries of the same fact. Unmapped event names
// and actions return ok=false; the handler acknowledges them with 204
// and does not ingest a RawEvent.
func githubWebhookEvent(eventName string, payload map[string]any) (typ, ext, title string, ok bool) {
	switch eventName {
	case "issues":
		return githubIssuesWebhook(payload)
	case "push":
		return githubPushWebhook(payload)
	case "pull_request":
		return githubPullRequestWebhook(payload)
	case "pull_request_review":
		return githubPullRequestReviewWebhook(payload)
	case "release":
		return githubReleaseWebhook(payload)
	case "create":
		return githubRefWebhook("create", "created", payload)
	case "delete":
		return githubRefWebhook("delete", "deleted", payload)
	case "fork":
		return githubForkWebhook(payload)
	case "repository":
		return githubRepositoryWebhook(payload)
	case "public":
		return githubPublicWebhook(payload)
	case "discussion":
		return githubDiscussionWebhook(payload)
	default:
		return "", "", "", false
	}
}

func githubIssuesWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	action := githubString(payload["action"])
	switch action {
	case "opened", "closed", "reopened", "deleted":
	default:
		return "", "", "", false
	}
	issue := githubMap(payload["issue"])
	id := githubID(issue["id"])
	if id == "" {
		return "", "", "", false
	}
	return "github.issue." + action, fmt.Sprintf("issue:%s:%s", id, action), githubString(issue["title"]), true
}

func githubPushWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	repo := githubMap(payload["repository"])
	id := githubID(repo["id"])
	after := githubString(payload["after"])
	if id == "" || after == "" {
		return "", "", "", false
	}
	ref := githubString(payload["ref"])
	return "github.repo.pushed", fmt.Sprintf("push:%s:%s", id, after), "Push to " + ref, true
}

func githubPullRequestWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	pr := githubMap(payload["pull_request"])
	id := githubID(pr["id"])
	if id == "" {
		return "", "", "", false
	}
	title = githubString(pr["title"])
	switch githubString(payload["action"]) {
	case "opened":
		return "github.pull_request.opened", fmt.Sprintf("pull:%s:opened", id), title, true
	case "reopened":
		return "github.pull_request.reopened", fmt.Sprintf("pull:%s:reopened", id), title, true
	case "closed":
		if githubBool(pr["merged"]) {
			return "github.pull_request.merged", fmt.Sprintf("pull:%s:merged", id), title, true
		}
		return "github.pull_request.closed", fmt.Sprintf("pull:%s:closed", id), title, true
	default:
		return "", "", "", false
	}
}

func githubPullRequestReviewWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	if githubString(payload["action"]) != "submitted" {
		return "", "", "", false
	}
	review := githubMap(payload["review"])
	id := githubID(review["id"])
	if id == "" {
		return "", "", "", false
	}
	state := strings.ToLower(githubString(review["state"]))
	switch state {
	case "approved":
		typ = "github.pull_request.approved"
	case "changes_requested":
		typ = "github.pull_request.changes_requested"
	default:
		return "", "", "", false
	}
	title = githubString(githubMap(payload["pull_request"])["title"])
	return typ, fmt.Sprintf("review:%s:%s", id, state), title, true
}

func githubReleaseWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	action := githubString(payload["action"])
	switch action {
	case "published", "unpublished", "deleted":
	default:
		return "", "", "", false
	}
	rel := githubMap(payload["release"])
	id := githubID(rel["id"])
	if id == "" {
		return "", "", "", false
	}
	title = strings.TrimSpace(githubString(rel["name"]))
	if title == "" {
		title = githubString(rel["tag_name"])
	}
	return "github.release." + action, fmt.Sprintf("release:%s:%s", id, action), title, true
}

func githubRefWebhook(event, verb string, payload map[string]any) (typ, ext, title string, ok bool) {
	refType := githubString(payload["ref_type"])
	ref := githubString(payload["ref"])
	id := githubID(githubMap(payload["repository"])["id"])
	if id == "" || ref == "" {
		return "", "", "", false
	}
	var object, kind string
	switch refType {
	case "branch":
		object, kind = "branch", "Branch"
	case "tag":
		object, kind = "tag", "Tag"
	default:
		return "", "", "", false
	}
	return "github." + object + "." + verb, fmt.Sprintf("%s:%s:%s:%s", event, id, refType, ref), kind + " " + ref + " " + verb, true
}

func githubForkWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	forkee := githubMap(payload["forkee"])
	id := githubID(forkee["id"])
	if id == "" {
		return "", "", "", false
	}
	name := githubString(forkee["full_name"])
	title = "Forked"
	if name != "" {
		title = "Forked to " + name
	}
	return "github.repo.forked", "fork:" + id, title, true
}

func githubRepositoryWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	action := githubString(payload["action"])
	switch action {
	case "created", "deleted", "archived", "unarchived", "publicized", "privatized", "renamed", "transferred":
		return githubRepoAction(payload, action)
	default:
		return "", "", "", false
	}
}

func githubPublicWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	// The public event is the same fact as repository.publicized.
	// Shared type and ExternalID let a double delivery dedupe.
	return githubRepoAction(payload, "publicized")
}

func githubRepoAction(payload map[string]any, action string) (typ, ext, title string, ok bool) {
	repo := githubMap(payload["repository"])
	id := githubID(repo["id"])
	if id == "" {
		return "", "", "", false
	}
	name := githubString(repo["full_name"])
	title = "Repository " + action
	if name != "" {
		title = "Repository " + name + " " + action
	}
	return "github.repo." + action, fmt.Sprintf("repo:%s:%s", id, action), title, true
}

func githubDiscussionWebhook(payload map[string]any) (typ, ext, title string, ok bool) {
	action := githubString(payload["action"])
	switch action {
	case "created", "closed", "reopened", "deleted", "answered":
	default:
		return "", "", "", false
	}
	discussion := githubMap(payload["discussion"])
	id := githubID(discussion["id"])
	if id == "" {
		return "", "", "", false
	}
	return "github.discussion." + action, fmt.Sprintf("discussion:%s:%s", id, action), githubString(discussion["title"]), true
}

func githubMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func githubString(v any) string {
	s, _ := v.(string)
	return s
}

func githubBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func githubID(v any) string {
	switch id := v.(type) {
	case float64:
		return fmt.Sprintf("%d", int64(id))
	case int64:
		return fmt.Sprintf("%d", id)
	case int:
		return fmt.Sprintf("%d", id)
	case string:
		return id
	default:
		return ""
	}
}
