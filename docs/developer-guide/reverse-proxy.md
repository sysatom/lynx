# Reverse proxy for GitHub OAuth (M3)

Lynx is LAN-first. For GitHub OAuth callback and webhooks, expose only the needed paths over HTTPS:

- `GET /api/v1/oauth/github/callback`
- `POST /api/v1/oauth/github/webhook`

Set in `lynx.yaml`:

```yaml
connectors:
  github:
    enabled: true
    client_id: "..."
    client_secret: "..."
    webhook_secret: "..."
    redirect_url: "https://lynx.example.com/api/v1/oauth/github/callback"

trusted_proxies: ["10.0.0.0/8"]
allowed_hosts: ["lynx.example.com"]
```
