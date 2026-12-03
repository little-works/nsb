package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MoeForge/moejs"
)

const (
	hookTimeout = 5 * time.Second
	hookMemory  = 64 << 20
)

// HookLog receives output from a hook's log() calls. The desktop sets it to
// append into the kernel log, so scripts show up in the logs page.
var HookLog = func(string) {}

type hookLogKey struct{}

// WithHookLog captures log() output from hooks run with ctx.
func WithHookLog(ctx context.Context, fn func(string)) context.Context {
	return context.WithValue(ctx, hookLogKey{}, fn)
}

// RunHook evaluates one hook function. A missing export is an error: a hook
// that silently does nothing hides typos.
func RunHook(ctx context.Context, source, name string, input Object) (Object, error) {
	if strings.TrimSpace(source) == "" {
		out := obj(input["singbox"])
		if out == nil {
			return nil, fmt.Errorf("configuration must be an object")
		}
		return out, nil
	}
	ctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	sink := HookLog
	if fn, ok := ctx.Value(hookLogKey{}).(func(string)); ok {
		sink = fn
	}

	mod, err := moejs.Compile(name+".js", source)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	hook, err := mod.Hook(name)
	if err != nil {
		return nil, fmt.Errorf("%s must export %s", name, name)
	}
	rt := moejs.NewRuntime(moejs.Options{MemoryLimit: hookMemory, DisableDynamicCode: true})
	if err = rt.SetGlobal("log", moejs.NativeFunc(logFunc(sink, rt))); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err = rt.Load(mod); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(context.Cause(ctx)) })
	defer stop()

	arg, err := rt.FromGo(input)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	res, err := rt.Call(hook, arg)
	if err != nil {
		var interrupted *moejs.InterruptedError
		if errors.As(err, &interrupted) && ctx.Err() != nil {
			return nil, fmt.Errorf("%s: %w", name, ctx.Err())
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var out Object
	if err = rt.Unmarshal(res, &out); err != nil || out == nil {
		return nil, fmt.Errorf("%s must return a configuration object", name)
	}
	return out, nil
}

func logFunc(sink func(string), rt *moejs.Runtime) func(*moejs.Realm, moejs.Value, []moejs.Value) (moejs.Value, error) {
	return func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		parts := make([]string, 0, len(args))
		for _, a := range args {
			// Objects and arrays print as indented JSON instead of "[object Object]".
			if a.IsObject() {
				var v any
				if err := rt.Unmarshal(a, &v); err == nil {
					if b, err := json.MarshalIndent(v, "", "  "); err == nil {
						parts = append(parts, string(b))
						continue
					}
				}
			}
			v, err := r.ToString(a)
			if err != nil {
				return moejs.Undefined(), err
			}
			parts = append(parts, v.GoString())
		}
		sink(strings.Join(parts, " "))
		return moejs.Undefined(), nil
	}
}

// SnippetHookTemplate is the empty snippet hook stored with new snippets.
const SnippetHookTemplate = `export function onSnippet({ snippet, singbox, remote, clash }) {
  return singbox;
}
`

// ProfileHookTemplate is the empty profile hook; onFinalize stays because the
// kernel calls it before every start.
const ProfileHookTemplate = `export function onGenerate({ singbox, snippets }) {
  return singbox;
}

export function onFinalize({ singbox }) {
  return singbox;
}
`
