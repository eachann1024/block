package wasmrt

import (
	"context"
	"errors"
	"io"
	"strconv"
)

// Convert starts a fresh, read-only QJS instance. No RPC, notebook mount,
// environment grants or long-lived plugin state cross this boundary.
func (e *Engine) Convert(ctx context.Context, dir, entry string, input io.Reader, limit int64) ([]byte, error) {
	rel, err := ValidateEntryPath(entry, ".js", ".mjs")
	if err != nil {
		return nil, err
	}
	code, err := e.qjsWasm()
	if err != nil {
		return nil, err
	}
	root, _, err := openRegularPluginEntry(dir, rel)
	if err != nil {
		return nil, err
	}
	bootstrap := `import * as std from 'qjs:std'; import convert from ` + strconv.Quote("/plugin/"+rel) + `;
 const request = JSON.parse(std.in.getline());
 const read = () => { const line = std.in.getline(); return line == null ? null : JSON.parse(line) };
 const result = convert(request, read);
 std.out.puts(JSON.stringify(result)); std.out.flush();`
	sess, err := e.startWasmSession(ctx, root, code, []string{"qjs", "--stack-size", qjsStackSizeKiB, "--memory-limit", "67108864", "-m", "-e", bootstrap}, StartOptions{}, true)
	if err != nil {
		return nil, err
	}
	defer sess.Kill()
	stop := context.AfterFunc(ctx, func() { _ = sess.Kill() })
	defer stop()
	written := make(chan error, 1)
	go func() {
		_, err := io.Copy(sess.Stdin(), input)
		_ = sess.Stdin().Close()
		written <- err
	}()
	raw, err := io.ReadAll(io.LimitReader(sess.Stdout(), limit+1))
	if int64(len(raw)) > limit {
		err = errors.New("converter output exceeds limit")
	}
	if err != nil {
		_ = sess.Kill()
	}
	runErr := sess.Wait()
	if writeErr := <-written; writeErr != nil {
		return nil, writeErr
	}
	if err != nil {
		return nil, err
	}
	if runErr != nil {
		return nil, runErr
	}
	return raw, ctx.Err()
}
