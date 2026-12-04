package trello

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	trelloOAuthRequestTokenURL = "https://trello.com/1/OAuthGetRequestToken"
	trelloOAuthAuthorizeURL    = "https://trello.com/1/OAuthAuthorizeToken"
	trelloOAuthAccessTokenURL  = "https://trello.com/1/OAuthGetAccessToken"
)

type oauth1Token struct {
	Token  string
	Secret string
}

type trelloOAuth1 struct {
	ConsumerKey    string
	ConsumerSecret string
	Client         *http.Client
	now            func() time.Time
	nonce          func() string
}

func (o trelloOAuth1) client() *http.Client {
	if o.Client != nil {
		return o.Client
	}
	return trelloHTTPClient
}

func (o trelloOAuth1) timestamp() string {
	if o.now != nil {
		return strconv.FormatInt(o.now().Unix(), 10)
	}
	return strconv.FormatInt(time.Now().Unix(), 10)
}

func (o trelloOAuth1) nextNonce() string {
	if o.nonce != nil {
		return o.nonce()
	}
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func oauth1PercentEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' || c == '~' {
			_ = b.WriteByte(c)
			continue
		}
		_, _ = fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

func oauth1BaseURL(raw string) (string, url.Values, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Host)
	if (scheme == "http" && strings.HasSuffix(host, ":80")) || (scheme == "https" && strings.HasSuffix(host, ":443")) {
		host = u.Hostname()
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	return scheme + "://" + host + path, u.Query(), nil
}

func oauth1Signature(method, rawURL, consumerSecret, tokenSecret string, oauthParams map[string]string) (string, error) {
	baseURL, query, err := oauth1BaseURL(rawURL)
	if err != nil {
		return "", err
	}
	type kv struct{ k, v string }
	var pairs []kv
	for k, vs := range query {
		for _, v := range vs {
			pairs = append(pairs, kv{k, v})
		}
	}
	for k, v := range oauthParams {
		if k == "oauth_signature" {
			continue
		}
		pairs = append(pairs, kv{k, v})
	}
	sort.Slice(pairs, func(i, j int) bool {
		ekI, ekJ := oauth1PercentEncode(pairs[i].k), oauth1PercentEncode(pairs[j].k)
		if ekI == ekJ {
			return oauth1PercentEncode(pairs[i].v) < oauth1PercentEncode(pairs[j].v)
		}
		return ekI < ekJ
	})
	enc := make([]string, 0, len(pairs))
	for _, p := range pairs {
		enc = append(enc, oauth1PercentEncode(p.k)+"="+oauth1PercentEncode(p.v))
	}
	paramStr := strings.Join(enc, "&")
	base := strings.ToUpper(method) + "&" + oauth1PercentEncode(baseURL) + "&" + oauth1PercentEncode(paramStr)
	key := oauth1PercentEncode(consumerSecret) + "&" + oauth1PercentEncode(tokenSecret)
	mac := hmac.New(sha1.New, []byte(key))
	_, _ = mac.Write([]byte(base))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

func oauth1AuthHeader(oauthParams map[string]string) string {
	keys := make([]string, 0, len(oauthParams))
	for k := range oauthParams {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, k, oauth1PercentEncode(oauthParams[k])))
	}
	return "OAuth " + strings.Join(parts, ", ")
}

func (o trelloOAuth1) oauthParams(token, callback, verifier string) map[string]string {
	p := map[string]string{
		"oauth_consumer_key":     o.ConsumerKey,
		"oauth_nonce":            o.nextNonce(),
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        o.timestamp(),
		"oauth_version":          "1.0",
	}
	if token != "" {
		p["oauth_token"] = token
	}
	if callback != "" {
		p["oauth_callback"] = callback
	}
	if verifier != "" {
		p["oauth_verifier"] = verifier
	}
	return p
}

func (o trelloOAuth1) signedRequest(ctx context.Context, method, rawURL, tokenSecret string, oauthParams map[string]string) (*http.Response, error) {
	sig, err := oauth1Signature(method, rawURL, o.ConsumerSecret, tokenSecret, oauthParams)
	if err != nil {
		return nil, err
	}
	oauthParams["oauth_signature"] = sig
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", oauth1AuthHeader(oauthParams))
	return o.client().Do(req)
}

func parseOAuthTokenForm(body []byte) (oauth1Token, error) {
	vals, err := url.ParseQuery(string(body))
	if err != nil {
		return oauth1Token{}, err
	}
	tok := oauth1Token{Token: vals.Get("oauth_token"), Secret: vals.Get("oauth_token_secret")}
	if tok.Token == "" || tok.Secret == "" {
		return oauth1Token{}, errors.New("invalid oauth token response")
	}
	return tok, nil
}

func (o trelloOAuth1) RequestToken(ctx context.Context, callbackURL string) (oauth1Token, error) {
	params := o.oauthParams("", callbackURL, "")
	resp, err := o.signedRequest(ctx, http.MethodPost, trelloOAuthRequestTokenURL, "", params)
	if err != nil {
		return oauth1Token{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return oauth1Token{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return oauth1Token{}, fmt.Errorf("trello request token status %d", resp.StatusCode)
	}
	return parseOAuthTokenForm(body)
}

func trelloAuthorizeURL(requestToken, appName, scope, expiration string) string {
	q := url.Values{}
	q.Set("oauth_token", requestToken)
	if appName != "" {
		q.Set("name", appName)
	}
	if scope != "" {
		q.Set("scope", scope)
	}
	if expiration != "" {
		q.Set("expiration", expiration)
	}
	return trelloOAuthAuthorizeURL + "?" + q.Encode()
}

func (o trelloOAuth1) AccessToken(ctx context.Context, request oauth1Token, verifier string) (oauth1Token, error) {
	params := o.oauthParams(request.Token, "", verifier)
	resp, err := o.signedRequest(ctx, http.MethodPost, trelloOAuthAccessTokenURL, request.Secret, params)
	if err != nil {
		return oauth1Token{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return oauth1Token{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return oauth1Token{}, fmt.Errorf("trello access token status %d", resp.StatusCode)
	}
	return parseOAuthTokenForm(body)
}
