package postman

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/buger/jsonparser"
	"golang.org/x/sync/singleflight"
)

const (
	defaultBaseURL  = "https://api.getpostman.com"
	defaultCacheTTL = 60 * time.Second
)

type cacheEntry struct {
	data    json.RawMessage
	expires time.Time
}

type Client struct {
	apiKey  string
	baseURL string
	http    *http.Client

	cacheTTL time.Duration
	cacheMu  sync.RWMutex
	cache    map[string]cacheEntry

	sf singleflight.Group
}

func NewClient(apiKey string) *Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &Client{
		apiKey:   apiKey,
		baseURL:  defaultBaseURL,
		http:     &http.Client{Timeout: 30 * time.Second, Transport: transport},
		cacheTTL: defaultCacheTTL,
		cache:    make(map[string]cacheEntry),
	}
}

func (c *Client) cacheLoad(key string) (json.RawMessage, bool) {
	c.cacheMu.RLock()
	e, ok := c.cache[key]
	c.cacheMu.RUnlock()
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.data, true
}

func (c *Client) cacheStore(key string, data json.RawMessage) {
	c.cacheMu.Lock()
	c.cache[key] = cacheEntry{data: data, expires: time.Now().Add(c.cacheTTL)}
	c.cacheMu.Unlock()
}

// cacheInvalidate drops every cached entry whose URL contains any of the given
// path fragments. Used after mutations so only related resources are evicted.
func (c *Client) cacheInvalidate(fragments ...string) {
	if len(fragments) == 0 {
		return
	}
	c.cacheMu.Lock()
	for k := range c.cache {
		for _, f := range fragments {
			if strings.Contains(k, f) {
				delete(c.cache, k)
				break
			}
		}
	}
	c.cacheMu.Unlock()
}

type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("postman api: status %d: %s", e.StatusCode, e.Body)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, invalidate ...string) (json.RawMessage, error) {
	if c.apiKey == "" {
		return nil, errors.New("POSTMAN_API_KEY is not set")
	}

	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	if method == http.MethodGet {
		if cached, ok := c.cacheLoad(u); ok {
			return cached, nil
		}
		// Collapse concurrent identical GETs into a single in-flight request.
		v, err, _ := c.sf.Do(u, func() (any, error) {
			if cached, ok := c.cacheLoad(u); ok {
				return cached, nil
			}
			raw, err := c.send(ctx, method, u, nil)
			if err != nil {
				return nil, err
			}
			c.cacheStore(u, raw)
			return raw, nil
		})
		if err != nil {
			return nil, err
		}
		return v.(json.RawMessage), nil
	}

	raw, err := c.send(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	c.cacheInvalidate(invalidate...)
	return raw, nil
}

func (c *Client) send(ctx context.Context, method, u string, body any) (json.RawMessage, error) {
	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal body: %w", err)
		}
		reqBody = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, u, reqBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("X-Api-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	var reader io.Reader = resp.Body
	if resp.Header.Get("Content-Encoding") == "gzip" {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader: %w", err)
		}
		defer gz.Close()
		reader = gz
	}

	raw, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{StatusCode: resp.StatusCode, Body: string(raw)}
	}
	return raw, nil
}

func (c *Client) Me(ctx context.Context) (json.RawMessage, error) {
	return c.do(ctx, http.MethodGet, "/me", nil, nil)
}

func workspaceQuery(workspaceID string) url.Values {
	if workspaceID == "" {
		return nil
	}
	return url.Values{"workspace": []string{workspaceID}}
}

// pageQuery appends Postman's cursor pagination params (cursor, limit) to q.
// Both are optional — Postman API ignores them on endpoints that don't paginate.
func pageQuery(q url.Values, cursor string, limit int) url.Values {
	if cursor == "" && limit <= 0 {
		return q
	}
	if q == nil {
		q = url.Values{}
	}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	return q
}

func (c *Client) ListWorkspaces(ctx context.Context, include, cursor string, limit int) (json.RawMessage, error) {
	raw, err := c.do(ctx, http.MethodGet, "/workspaces", pageQuery(nil, cursor, limit), nil)
	if err != nil {
		return nil, err
	}
	return trimList(raw, "workspaces", []string{"id", "name", "type", "visibility"}, include), nil
}

func (c *Client) GetWorkspace(ctx context.Context, id string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodGet, "/workspaces/"+url.PathEscape(id), nil, nil)
}

func (c *Client) CreateWorkspace(ctx context.Context, name, wsType, description string) (json.RawMessage, error) {
	if wsType == "" {
		wsType = "personal"
	}
	body := map[string]any{
		"workspace": map[string]any{
			"name":        name,
			"type":        wsType,
			"description": description,
		},
	}
	return c.do(ctx, http.MethodPost, "/workspaces", nil, body, "/workspaces")
}

func (c *Client) UpdateWorkspace(ctx context.Context, id, name, wsType, description string) (json.RawMessage, error) {
	ws := map[string]any{}
	if name != "" {
		ws["name"] = name
	}
	if wsType != "" {
		ws["type"] = wsType
	}
	if description != "" {
		ws["description"] = description
	}
	return c.do(ctx, http.MethodPut, "/workspaces/"+url.PathEscape(id), nil, map[string]any{"workspace": ws}, "/workspaces")
}

func (c *Client) DeleteWorkspace(ctx context.Context, id string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodDelete, "/workspaces/"+url.PathEscape(id), nil, nil, "/workspaces")
}

func (c *Client) ListCollections(ctx context.Context, workspaceID, include, cursor string, limit int) (json.RawMessage, error) {
	q := workspaceQuery(workspaceID)
	raw, err := c.do(ctx, http.MethodGet, "/collections", pageQuery(q, cursor, limit), nil)
	if err != nil {
		return nil, err
	}
	return trimList(raw, "collections", []string{"uid", "name", "owner", "updatedAt", "isPublic"}, include), nil
}

// trimList projects a {<key>: [...]} response, keeping only the listed fields on each entry.
// include: "summary" (default) trims; "full" returns the raw response unchanged.
//
// Uses jsonparser to stream over the array without materializing the whole
// document into a map[string]any, which is the hot path on large lists.
func trimList(raw json.RawMessage, key string, keep []string, include string) json.RawMessage {
	if include == "" {
		include = "summary"
	}
	if include != "summary" {
		return raw
	}

	var out bytes.Buffer
	out.Grow(len(raw) / 4)
	out.WriteByte('{')
	out.WriteByte('"')
	out.WriteString(key)
	out.WriteString(`":[`)

	first := true
	_, err := jsonparser.ArrayEach(raw, func(value []byte, _ jsonparser.ValueType, _ int, _ error) {
		if !first {
			out.WriteByte(',')
		}
		first = false
		out.WriteByte('{')
		keptAny := false
		for _, k := range keep {
			v, vt, _, err := jsonparser.Get(value, k)
			if err != nil {
				continue
			}
			if keptAny {
				out.WriteByte(',')
			}
			keptAny = true
			out.WriteByte('"')
			out.WriteString(k)
			out.WriteString(`":`)
			writeJSONValue(&out, v, vt)
		}
		out.WriteByte('}')
	}, key)
	if err != nil {
		return raw
	}
	out.WriteByte(']')
	// Preserve pagination metadata (e.g. nextCursor) when the API returns it.
	if meta, _, _, mErr := jsonparser.Get(raw, "meta"); mErr == nil {
		out.WriteString(`,"meta":`)
		out.Write(meta)
	}
	out.WriteByte('}')
	return out.Bytes()
}

// writeJSONValue serializes a jsonparser value back to JSON. Strings need
// quoting; other types are already in their JSON form.
func writeJSONValue(buf *bytes.Buffer, v []byte, vt jsonparser.ValueType) {
	switch vt {
	case jsonparser.String:
		// jsonparser strips surrounding quotes but leaves escapes intact.
		buf.WriteByte('"')
		buf.Write(v)
		buf.WriteByte('"')
	case jsonparser.Null:
		buf.WriteString("null")
	default:
		buf.Write(v)
	}
}

func (c *Client) GetCollection(ctx context.Context, uid, include string) (json.RawMessage, error) {
	raw, err := c.do(ctx, http.MethodGet, "/collections/"+url.PathEscape(uid), nil, nil)
	if err != nil {
		return nil, err
	}
	return trimCollection(raw, include), nil
}

// trimCollection prunes a Postman collection response to reduce token usage.
// include:
//   - "structure" (default): folder tree + per-request {name, method, url}; drops bodies, headers, responses, scripts
//   - "requests": full requests, drops response/example arrays
//   - "full" / unknown: returned unchanged
//
// Streams the items array via jsonparser; only the chosen fields per item are
// copied, so very large collections no longer pay for a full Unmarshal/Marshal.
func trimCollection(raw json.RawMessage, include string) json.RawMessage {
	if include == "" {
		include = "structure"
	}
	if include != "structure" && include != "requests" {
		return raw
	}

	collBytes, _, _, err := jsonparser.Get(raw, "collection")
	if err != nil {
		return raw
	}
	itemsBytes, _, _, err := jsonparser.Get(collBytes, "item")
	if err != nil {
		// Nothing to trim; pass through.
		return raw
	}

	var items bytes.Buffer
	items.Grow(len(itemsBytes) / 4)
	items.WriteByte('[')
	first := true
	_, _ = jsonparser.ArrayEach(itemsBytes, func(value []byte, _ jsonparser.ValueType, _ int, _ error) {
		if !first {
			items.WriteByte(',')
		}
		first = false
		writeTrimmedItem(&items, value, include)
	})
	items.WriteByte(']')

	// Rebuild collection with the trimmed item array, leaving every other field intact.
	newColl, err := jsonparser.Set(collBytes, items.Bytes(), "item")
	if err != nil {
		return raw
	}
	out, err := jsonparser.Set(raw, newColl, "collection")
	if err != nil {
		return raw
	}
	return out
}

func writeTrimmedItem(buf *bytes.Buffer, item []byte, include string) {
	name, _, _, _ := jsonparser.Get(item, "name")
	subItems, _, _, subErr := jsonparser.Get(item, "item")
	if subErr == nil {
		// Folder: recurse.
		buf.WriteString(`{"name":`)
		writeJSONString(buf, name)
		buf.WriteString(`,"item":[`)
		first := true
		_, _ = jsonparser.ArrayEach(subItems, func(value []byte, _ jsonparser.ValueType, _ int, _ error) {
			if !first {
				buf.WriteByte(',')
			}
			first = false
			writeTrimmedItem(buf, value, include)
		})
		buf.WriteString(`]}`)
		return
	}

	switch include {
	case "structure":
		buf.WriteString(`{"name":`)
		writeJSONString(buf, name)
		if req, _, _, err := jsonparser.Get(item, "request"); err == nil {
			if method, mt, _, err := jsonparser.Get(req, "method"); err == nil {
				buf.WriteString(`,"method":`)
				writeJSONValue(buf, method, mt)
			}
			urlVal, urlType, _, urlErr := jsonparser.Get(req, "url")
			if urlErr == nil {
				buf.WriteString(`,"url":`)
				if urlType == jsonparser.Object {
					if raw, rt, _, err := jsonparser.Get(urlVal, "raw"); err == nil {
						writeJSONValue(buf, raw, rt)
					} else {
						// Fallback: write the url object verbatim.
						buf.Write(urlVal)
					}
				} else {
					writeJSONValue(buf, urlVal, urlType)
				}
			}
		}
		buf.WriteByte('}')
	case "requests":
		buf.WriteString(`{"name":`)
		writeJSONString(buf, name)
		if req, rt, _, err := jsonparser.Get(item, "request"); err == nil {
			buf.WriteString(`,"request":`)
			writeJSONValue(buf, req, rt)
		}
		buf.WriteByte('}')
	}
}

func writeJSONString(buf *bytes.Buffer, s []byte) {
	buf.WriteByte('"')
	buf.Write(s)
	buf.WriteByte('"')
}

func (c *Client) CreateCollection(ctx context.Context, workspaceID string, collection any) (json.RawMessage, error) {
	var q url.Values
	if workspaceID != "" {
		q = url.Values{"workspace": []string{workspaceID}}
	}
	return c.do(ctx, http.MethodPost, "/collections", q, map[string]any{"collection": collection}, "/collections")
}

func (c *Client) UpdateCollection(ctx context.Context, uid string, collection any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPut, "/collections/"+url.PathEscape(uid), nil, map[string]any{"collection": collection}, "/collections")
}

func (c *Client) DeleteCollection(ctx context.Context, uid string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodDelete, "/collections/"+url.PathEscape(uid), nil, nil, "/collections")
}

func (c *Client) ForkCollection(ctx context.Context, uid, workspaceID, label string) (json.RawMessage, error) {
	q := url.Values{"workspace": []string{workspaceID}}
	body := map[string]any{"label": label}
	return c.do(ctx, http.MethodPost, "/collections/fork/"+url.PathEscape(uid), q, body, "/collections")
}

func (c *Client) ListEnvironments(ctx context.Context, workspaceID, include, cursor string, limit int) (json.RawMessage, error) {
	q := workspaceQuery(workspaceID)
	raw, err := c.do(ctx, http.MethodGet, "/environments", pageQuery(q, cursor, limit), nil)
	if err != nil {
		return nil, err
	}
	return trimList(raw, "environments", []string{"uid", "name", "owner", "updatedAt"}, include), nil
}

func (c *Client) GetEnvironment(ctx context.Context, uid string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodGet, "/environments/"+url.PathEscape(uid), nil, nil)
}

func (c *Client) CreateEnvironment(ctx context.Context, workspaceID string, environment any) (json.RawMessage, error) {
	var q url.Values
	if workspaceID != "" {
		q = url.Values{"workspace": []string{workspaceID}}
	}
	return c.do(ctx, http.MethodPost, "/environments", q, map[string]any{"environment": environment}, "/environments")
}

func (c *Client) UpdateEnvironment(ctx context.Context, uid string, environment any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPut, "/environments/"+url.PathEscape(uid), nil, map[string]any{"environment": environment}, "/environments")
}

func (c *Client) DeleteEnvironment(ctx context.Context, uid string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodDelete, "/environments/"+url.PathEscape(uid), nil, nil, "/environments")
}

func (c *Client) ListMonitors(ctx context.Context, workspaceID, include, cursor string, limit int) (json.RawMessage, error) {
	q := workspaceQuery(workspaceID)
	raw, err := c.do(ctx, http.MethodGet, "/monitors", pageQuery(q, cursor, limit), nil)
	if err != nil {
		return nil, err
	}
	return trimList(raw, "monitors", []string{"uid", "name", "owner", "collectionUid", "environmentUid"}, include), nil
}

func (c *Client) RunMonitor(ctx context.Context, uid string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPost, "/monitors/"+url.PathEscape(uid)+"/run", nil, nil, "/monitors")
}

func (c *Client) ListMocks(ctx context.Context, workspaceID, include, cursor string, limit int) (json.RawMessage, error) {
	q := workspaceQuery(workspaceID)
	raw, err := c.do(ctx, http.MethodGet, "/mocks", pageQuery(q, cursor, limit), nil)
	if err != nil {
		return nil, err
	}
	return trimList(raw, "mocks", []string{"uid", "name", "owner", "mockUrl", "collection"}, include), nil
}
