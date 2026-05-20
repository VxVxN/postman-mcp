package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/VxVxN/postman-mcp/postman"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registerTools(s *server.MCPServer, c *postman.Client) {
	s.AddTool(
		mcp.NewTool("postman_me",
			mcp.WithDescription("Authenticated user."),
		),
		wrap(func(ctx context.Context, _ mcp.CallToolRequest) (json.RawMessage, error) {
			return c.Me(ctx)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_list_workspaces",
			mcp.WithDescription("List workspaces."),
			mcp.WithString("include", mcp.Description("summary (id,name,type,visibility) | full. Default: summary.")),
			mcp.WithString("cursor", mcp.Description("Pagination cursor from a previous response's meta.nextCursor.")),
			mcp.WithNumber("limit", mcp.Description("Max items per page (Postman API default if omitted).")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			return c.ListWorkspaces(ctx,
				req.GetString("include", "summary"),
				req.GetString("cursor", ""),
				req.GetInt("limit", 0),
			)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_get_workspace",
			mcp.WithDescription("Get workspace."),
			mcp.WithString("id", mcp.Required(), mcp.Description("Workspace id.")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			id, err := req.RequireString("id")
			if err != nil {
				return nil, err
			}
			return c.GetWorkspace(ctx, id)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_create_workspace",
			mcp.WithDescription("Create workspace."),
			mcp.WithString("name", mcp.Required()),
			mcp.WithString("type", mcp.Description("personal|team|private|public. Default: personal.")),
			mcp.WithString("description"),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			name, err := req.RequireString("name")
			if err != nil {
				return nil, err
			}
			return c.CreateWorkspace(ctx, name, req.GetString("type", ""), req.GetString("description", ""))
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_update_workspace",
			mcp.WithDescription("Update workspace (partial)."),
			mcp.WithString("id", mcp.Required()),
			mcp.WithString("name"),
			mcp.WithString("type"),
			mcp.WithString("description"),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			id, err := req.RequireString("id")
			if err != nil {
				return nil, err
			}
			return c.UpdateWorkspace(ctx, id, req.GetString("name", ""), req.GetString("type", ""), req.GetString("description", ""))
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_delete_workspace",
			mcp.WithDescription("Delete workspace."),
			mcp.WithString("id", mcp.Required()),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			id, err := req.RequireString("id")
			if err != nil {
				return nil, err
			}
			return c.DeleteWorkspace(ctx, id)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_list_collections",
			mcp.WithDescription("List collections."),
			mcp.WithString("workspace", mcp.Description("Filter by workspace id.")),
			mcp.WithString("include", mcp.Description("summary (uid,name,owner,updatedAt,isPublic) | full. Default: summary.")),
			mcp.WithString("cursor", mcp.Description("Pagination cursor from a previous response's meta.nextCursor.")),
			mcp.WithNumber("limit", mcp.Description("Max items per page (Postman API default if omitted).")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			return c.ListCollections(ctx,
				req.GetString("workspace", ""),
				req.GetString("include", "summary"),
				req.GetString("cursor", ""),
				req.GetInt("limit", 0),
			)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_get_collection",
			mcp.WithDescription("Get collection (trimmed by default)."),
			mcp.WithString("uid", mcp.Required()),
			mcp.WithString("include", mcp.Description("structure (folders + name/method/url) | requests (full, no examples) | full. Default: structure.")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			return c.GetCollection(ctx, uid, req.GetString("include", "structure"))
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_create_collection",
			mcp.WithDescription("Create collection (Postman v2.1 schema)."),
			mcp.WithString("workspace", mcp.Description("Workspace id.")),
			mcp.WithObject("collection", mcp.Required(), mcp.Description("v2.1 body; requires info.name and info.schema.")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			coll, err := requireObject(req, "collection")
			if err != nil {
				return nil, err
			}
			return c.CreateCollection(ctx, req.GetString("workspace", ""), coll)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_update_collection",
			mcp.WithDescription("Replace collection (v2.1)."),
			mcp.WithString("uid", mcp.Required()),
			mcp.WithObject("collection", mcp.Required(), mcp.Description("Full v2.1 body.")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			coll, err := requireObject(req, "collection")
			if err != nil {
				return nil, err
			}
			return c.UpdateCollection(ctx, uid, coll)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_delete_collection",
			mcp.WithDescription("Delete collection."),
			mcp.WithString("uid", mcp.Required()),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			return c.DeleteCollection(ctx, uid)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_fork_collection",
			mcp.WithDescription("Fork collection into workspace."),
			mcp.WithString("uid", mcp.Required(), mcp.Description("Source uid.")),
			mcp.WithString("workspace", mcp.Required(), mcp.Description("Destination workspace id.")),
			mcp.WithString("label", mcp.Required(), mcp.Description("Fork label.")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			ws, err := req.RequireString("workspace")
			if err != nil {
				return nil, err
			}
			label, err := req.RequireString("label")
			if err != nil {
				return nil, err
			}
			return c.ForkCollection(ctx, uid, ws, label)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_list_environments",
			mcp.WithDescription("List environments."),
			mcp.WithString("workspace", mcp.Description("Filter by workspace id.")),
			mcp.WithString("include", mcp.Description("summary (uid,name,owner,updatedAt) | full. Default: summary.")),
			mcp.WithString("cursor", mcp.Description("Pagination cursor from a previous response's meta.nextCursor.")),
			mcp.WithNumber("limit", mcp.Description("Max items per page (Postman API default if omitted).")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			return c.ListEnvironments(ctx,
				req.GetString("workspace", ""),
				req.GetString("include", "summary"),
				req.GetString("cursor", ""),
				req.GetInt("limit", 0),
			)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_get_environment",
			mcp.WithDescription("Get environment."),
			mcp.WithString("uid", mcp.Required()),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			return c.GetEnvironment(ctx, uid)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_create_environment",
			mcp.WithDescription("Create environment."),
			mcp.WithString("workspace", mcp.Description("Workspace id.")),
			mcp.WithObject("environment", mcp.Required(), mcp.Description(`Body: {name, values:[{key,value,type,enabled}]}.`)),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			env, err := requireObject(req, "environment")
			if err != nil {
				return nil, err
			}
			return c.CreateEnvironment(ctx, req.GetString("workspace", ""), env)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_update_environment",
			mcp.WithDescription("Replace environment."),
			mcp.WithString("uid", mcp.Required()),
			mcp.WithObject("environment", mcp.Required(), mcp.Description("Full body.")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			env, err := requireObject(req, "environment")
			if err != nil {
				return nil, err
			}
			return c.UpdateEnvironment(ctx, uid, env)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_delete_environment",
			mcp.WithDescription("Delete environment."),
			mcp.WithString("uid", mcp.Required()),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			return c.DeleteEnvironment(ctx, uid)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_list_monitors",
			mcp.WithDescription("List monitors."),
			mcp.WithString("workspace", mcp.Description("Filter by workspace id.")),
			mcp.WithString("include", mcp.Description("summary (uid,name,owner,collectionUid,environmentUid) | full. Default: summary.")),
			mcp.WithString("cursor", mcp.Description("Pagination cursor from a previous response's meta.nextCursor.")),
			mcp.WithNumber("limit", mcp.Description("Max items per page (Postman API default if omitted).")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			return c.ListMonitors(ctx,
				req.GetString("workspace", ""),
				req.GetString("include", "summary"),
				req.GetString("cursor", ""),
				req.GetInt("limit", 0),
			)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_run_monitor",
			mcp.WithDescription("Run monitor."),
			mcp.WithString("uid", mcp.Required()),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			uid, err := req.RequireString("uid")
			if err != nil {
				return nil, err
			}
			return c.RunMonitor(ctx, uid)
		}),
	)

	s.AddTool(
		mcp.NewTool("postman_list_mocks",
			mcp.WithDescription("List mocks."),
			mcp.WithString("workspace", mcp.Description("Filter by workspace id.")),
			mcp.WithString("include", mcp.Description("summary (uid,name,owner,mockUrl,collection) | full. Default: summary.")),
			mcp.WithString("cursor", mcp.Description("Pagination cursor from a previous response's meta.nextCursor.")),
			mcp.WithNumber("limit", mcp.Description("Max items per page (Postman API default if omitted).")),
		),
		wrap(func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error) {
			return c.ListMocks(ctx,
				req.GetString("workspace", ""),
				req.GetString("include", "summary"),
				req.GetString("cursor", ""),
				req.GetInt("limit", 0),
			)
		}),
	)
}

type rawHandler func(ctx context.Context, req mcp.CallToolRequest) (json.RawMessage, error)

func wrap(h rawHandler) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		raw, err := h(ctx, req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(raw)), nil
	}
}

func requireObject(req mcp.CallToolRequest, name string) (map[string]any, error) {
	args := req.GetArguments()
	v, ok := args[name]
	if !ok || v == nil {
		return nil, fmt.Errorf("%s is required", name)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an object", name)
	}
	return m, nil
}
