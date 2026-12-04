# Reverse proxy for GitHub, Slack, and Trello OAuth

Lynx is LAN-first. For GitHub, Slack, and Trello OAuth callbacks and inbound event deliveries, expose only the needed paths over HTTPS:

- `GET /api/v1/oauth/github/callback`
- `POST /api/v1/oauth/github/webhook`
- `GET /api/v1/oauth/slack/callback`
- `POST /api/v1/oauth/slack/webhook`
- `GET /api/v1/oauth/trello/callback`
- `HEAD /api/v1/oauth/trello/webhook`
- `POST /api/v1/oauth/trello/webhook`

Set in `lynx.yaml`:

```yaml
connectors:
  github:
    enabled: true
    client_id: "..."
    client_secret: "..."
    webhook_secret: "..."
    redirect_url: "https://lynx.example.com/api/v1/oauth/github/callback"
  slack:
    enabled: true
    client_id: "..."
    client_secret: "..."
    signing_secret: "..."
    redirect_url: "https://lynx.example.com/api/v1/oauth/slack/callback"
  trello:
    enabled: true
    api_key: "..."
    app_secret: "..."
    redirect_url: "https://lynx.example.com/api/v1/oauth/trello/callback"
    webhook_url: "https://lynx.example.com/api/v1/oauth/trello/webhook"

trusted_proxies: ["10.0.0.0/8"]
allowed_hosts: ["lynx.example.com"]
```
