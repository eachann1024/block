package plugins

// Host method spec data, part 1 (storage, notes, notebooks, workspace, editor,
// fs, crypto, http, exec, scheduler, ai). Owned by the host-core lane.
// Shapes and checks: apiref.go. Params must match the Go decode struct of the
// method's case clause; `bun run docs:check` verifies coverage and fields.

var hostMethodSpecsCore = []HostMethodSpec{
	{
		Method:     "host.notes.read",
		Permission: "notes:read",
		Summary:    APIText{Zh: "读取一篇 Markdown 笔记的正文和版本号。", En: "Read a Markdown note's content and revision."},
		Params: []APIFieldSpec{
			{Name: "notebook_root", Type: "string", Note: APIText{Zh: "笔记本根目录；省略为当前笔记本。", En: "Notebook root; defaults to the current notebook."}},
			{Name: "path", Type: "string", Required: true, Note: APIText{Zh: "相对笔记本根目录的路径。", En: "Path relative to the notebook root."}},
		},
		Returns: "{ path: string; content: string; revision: string }",
		Notes: []APIText{
			{Zh: "revision 是正文的 SHA-256，可传给 host.notes.write 防止覆盖别人的改动。", En: "revision is the SHA-256 of the content; pass it to host.notes.write to avoid overwriting concurrent edits."},
		},
		Example: `const { content } = callHost("host.notes.read", { path: "Inbox.md" });`,
	},
}
