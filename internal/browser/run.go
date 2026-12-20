package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
)

const (
	defaultRunTimeoutMs = 15000
	maxRunTimeoutMs     = 30000
	maxRunCodeBytes     = 16384
	maxRunLogLines      = 100
)

// RunResult summarizes a sandboxed browser_run script execution.
type RunResult struct {
	TabID  string         `json:"tabId"`
	URL    string         `json:"url"`
	Title  string         `json:"title"`
	Value  any            `json:"value,omitempty"`
	Logs   []string       `json:"logs,omitempty"`
	Errors []ConsoleEntry `json:"errors,omitempty"`
}

func makeTargetLocatorObj(
	vm *goja.Runtime,
	m *Manager,
	ctx context.Context,
	id string,
	workspaceRoot string,
	ref string,
	selector string,
	locator *LocatorOptions,
) *goja.Object {
	obj := vm.NewObject()
	throw := func(err error) {
		panic(vm.NewGoError(err))
	}

	_ = obj.Set("click", func(call goja.FunctionCall) goja.Value {
		opts := ClickOptions{Ref: ref, Selector: selector, Locator: locator}
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) && !goja.IsNull(call.Arguments[0]) {
			if mArg, ok := call.Arguments[0].Export().(map[string]any); ok {
				if btn, ok := mArg["button"].(string); ok {
					opts.Button = btn
				}
				if cc, ok := mArg["clickCount"].(int64); ok {
					opts.ClickCount = int(cc)
				}
			}
		}
		x, y, err := m.Click(ctx, id, opts)
		if err != nil {
			throw(err)
		}
		return vm.ToValue(map[string]any{"x": x, "y": y})
	})

	_ = obj.Set("dblclick", func(call goja.FunctionCall) goja.Value {
		x, y, err := m.Click(ctx, id, ClickOptions{Ref: ref, Selector: selector, Locator: locator, ClickCount: 2})
		if err != nil {
			throw(err)
		}
		return vm.ToValue(map[string]any{"x": x, "y": y})
	})

	_ = obj.Set("hover", func(call goja.FunctionCall) goja.Value {
		x, y, _, err := m.resolveTargetCenter(ctx, id, ref, selector, locator)
		if err != nil {
			throw(err)
		}
		res, err := m.Move(ctx, id, MoveOptions{X: &x, Y: &y})
		if err != nil {
			throw(err)
		}
		return vm.ToValue(res)
	})

	_ = obj.Set("fill", func(call goja.FunctionCall) goja.Value {
		text := ""
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) {
			text = call.Arguments[0].String()
		}
		if err := m.TypeWithLocator(ctx, id, text, ref, selector, locator, false); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})

	_ = obj.Set("type", func(call goja.FunctionCall) goja.Value {
		text := ""
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) {
			text = call.Arguments[0].String()
		}
		if err := m.TypeWithLocator(ctx, id, text, ref, selector, locator, true); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})

	_ = obj.Set("press", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("press(key) requires a key"))
		}
		if _, _, err := m.Click(ctx, id, ClickOptions{Ref: ref, Selector: selector, Locator: locator}); err != nil {
			throw(err)
		}
		key := call.Arguments[0].String()
		var mods []string
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
			if rawMods, ok := call.Arguments[1].Export().([]any); ok {
				for _, rm := range rawMods {
					if s, ok := rm.(string); ok {
						mods = append(mods, s)
					}
				}
			}
		}
		if err := m.PressKey(ctx, id, key, mods); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})

	_ = obj.Set("selectOption", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("selectOption requires a value or array of values"))
		}
		var vals []string
		switch v := call.Arguments[0].Export().(type) {
		case string:
			vals = []string{v}
		case []any:
			for _, item := range v {
				vals = append(vals, fmt.Sprint(item))
			}
		default:
			vals = []string{fmt.Sprint(v)}
		}
		picked, err := m.SelectOption(ctx, id, ref, selector, locator, vals)
		if err != nil {
			throw(err)
		}
		return vm.ToValue(picked)
	})

	_ = obj.Set("setInputFiles", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("setInputFiles requires a path or array of paths"))
		}
		var paths []string
		switch v := call.Arguments[0].Export().(type) {
		case string:
			paths = []string{v}
		case []any:
			for _, item := range v {
				paths = append(paths, fmt.Sprint(item))
			}
		default:
			throw(fmt.Errorf("setInputFiles expects a path string or array of paths"))
		}
		res, err := m.UploadFiles(ctx, id, workspaceRoot, UploadOptions{
			Ref:      ref,
			Selector: selector,
			Locator:  locator,
			Paths:    paths,
		})
		if err != nil {
			throw(err)
		}
		return vm.ToValue(res)
	})

	_ = obj.Set("waitFor", func(call goja.FunctionCall) goja.Value {
		state := "visible"
		timeout := 10000
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) && !goja.IsNull(call.Arguments[0]) {
			if mArg, ok := call.Arguments[0].Export().(map[string]any); ok {
				if s, ok := mArg["state"].(string); ok && s != "" {
					state = s
				}
				if t, ok := mArg["timeout"].(int64); ok && t > 0 {
					timeout = int(t)
				}
			}
		}
		_, err := m.Wait(ctx, id, WaitOptions{
			TimeoutMs: timeout,
			Conditions: []WaitCondition{{
				Kind:     "target",
				Ref:      ref,
				Selector: selector,
				Locator:  locator,
				State:    state,
			}},
		})
		if err != nil {
			throw(err)
		}
		return goja.Undefined()
	})

	_ = obj.Set("textContent", func(call goja.FunctionCall) goja.Value {
		p, err := m.probeTarget(ctx, id, ref, selector, locator)
		if err != nil {
			throw(err)
		}
		if !p.Attached {
			return goja.Null()
		}
		return vm.ToValue(p.Text)
	})

	_ = obj.Set("innerText", func(call goja.FunctionCall) goja.Value {
		p, err := m.probeTarget(ctx, id, ref, selector, locator)
		if err != nil {
			throw(err)
		}
		if !p.Attached {
			return goja.Null()
		}
		return vm.ToValue(p.InnerText)
	})

	_ = obj.Set("inputValue", func(call goja.FunctionCall) goja.Value {
		p, err := m.probeTarget(ctx, id, ref, selector, locator)
		if err != nil {
			throw(err)
		}
		if !p.Attached {
			return goja.Null()
		}
		return vm.ToValue(p.Value)
	})

	_ = obj.Set("isVisible", func(call goja.FunctionCall) goja.Value {
		p, err := m.probeTarget(ctx, id, ref, selector, locator)
		if err != nil {
			throw(err)
		}
		return vm.ToValue(p.Visible)
	})

	_ = obj.Set("count", func(call goja.FunctionCall) goja.Value {
		p, err := m.probeTarget(ctx, id, ref, selector, locator)
		if err != nil {
			throw(err)
		}
		return vm.ToValue(p.Count)
	})

	return obj
}

func parseExactOption(call goja.FunctionCall, idx int) (string, *bool) {
	if len(call.Arguments) <= idx || goja.IsUndefined(call.Arguments[idx]) || goja.IsNull(call.Arguments[idx]) {
		return "", nil
	}
	var name string
	var exact *bool
	if mArg, ok := call.Arguments[idx].Export().(map[string]any); ok {
		if n, ok := mArg["name"].(string); ok {
			name = n
		}
		if ex, ok := mArg["exact"].(bool); ok {
			exact = &ex
		}
	}
	return name, exact
}

// RunScript executes a bounded JavaScript automation snippet against a tab in an isolated sandboxed VM.
// The snippet runs outside the page context so it survives navigations and uses real trusted CDP inputs.
func (m *Manager) RunScript(ctx context.Context, id, workspaceRoot, code string, timeoutMs int) (RunResult, error) {
	if strings.TrimSpace(code) == "" {
		return RunResult{}, fmt.Errorf("code is required")
	}
	if len(code) > maxRunCodeBytes {
		return RunResult{}, fmt.Errorf("code exceeds %d byte limit", maxRunCodeBytes)
	}
	if timeoutMs <= 0 {
		timeoutMs = defaultRunTimeoutMs
	}
	if timeoutMs > maxRunTimeoutMs {
		timeoutMs = maxRunTimeoutMs
	}

	m.mu.Lock()
	t, ok := m.tabs[id]
	m.mu.Unlock()
	if !ok || t == nil {
		return RunResult{}, ErrTabNotFound
	}
	m.MarkAgentActivity(id)

	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))

	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-runCtx.Done():
			vm.Interrupt("browser_run timed out or cancelled")
		case <-stopWatch:
		}
	}()

	throw := func(err error) {
		panic(vm.NewGoError(err))
	}

	var logs []string
	appendLog := func(prefix string, args []goja.Value) {
		if len(logs) >= maxRunLogLines {
			return
		}
		parts := make([]string, len(args))
		for i, a := range args {
			if a == nil || goja.IsUndefined(a) {
				parts[i] = "undefined"
			} else {
				parts[i] = a.String()
			}
		}
		line := strings.Join(parts, " ")
		if prefix != "" {
			line = prefix + ": " + line
		}
		if len(line) > 512 {
			line = line[:512] + "…"
		}
		logs = append(logs, line)
	}

	consoleObj := vm.NewObject()
	_ = consoleObj.Set("log", func(call goja.FunctionCall) goja.Value {
		appendLog("", call.Arguments)
		return goja.Undefined()
	})
	_ = consoleObj.Set("warn", func(call goja.FunctionCall) goja.Value {
		appendLog("warn", call.Arguments)
		return goja.Undefined()
	})
	_ = consoleObj.Set("error", func(call goja.FunctionCall) goja.Value {
		appendLog("error", call.Arguments)
		return goja.Undefined()
	})
	_ = vm.Set("console", consoleObj)

	_ = vm.Set("snapshot", func(call goja.FunctionCall) goja.Value {
		snap, err := m.Snapshot(runCtx, id)
		if err != nil {
			throw(err)
		}
		return vm.ToValue(snap)
	})

	pageObj := vm.NewObject()
	_ = pageObj.Set("url", func(call goja.FunctionCall) goja.Value {
		if raw, err := m.Evaluate(runCtx, id, `location.href`); err == nil {
			if s, ok := raw.(string); ok {
				return vm.ToValue(s)
			}
		}
		return vm.ToValue(t.info().URL)
	})
	_ = pageObj.Set("title", func(call goja.FunctionCall) goja.Value {
		if raw, err := m.Evaluate(runCtx, id, `document.title || ''`); err == nil {
			if s, ok := raw.(string); ok {
				return vm.ToValue(s)
			}
		}
		return vm.ToValue(t.info().Title)
	})
	_ = pageObj.Set("goto", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.goto(url) requires a url"))
		}
		targetURL := call.Arguments[0].String()
		if err := m.Navigate(runCtx, id, targetURL); err != nil {
			throw(err)
		}
		waitUntil := "domcontentloaded"
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) && !goja.IsNull(call.Arguments[1]) {
			if opts, ok := call.Arguments[1].Export().(map[string]any); ok {
				if wu, ok := opts["waitUntil"].(string); ok && wu != "" {
					waitUntil = wu
				}
			}
		}
		_, _ = m.Wait(runCtx, id, WaitOptions{
			TimeoutMs:  15000,
			Conditions: []WaitCondition{{Kind: "load", State: waitUntil}},
		})
		return goja.Undefined()
	})
	_ = pageObj.Set("reload", func(call goja.FunctionCall) goja.Value {
		if err := m.Reload(runCtx, id); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})
	_ = pageObj.Set("goBack", func(call goja.FunctionCall) goja.Value {
		if err := m.Back(runCtx, id); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})
	_ = pageObj.Set("goForward", func(call goja.FunctionCall) goja.Value {
		if err := m.Forward(runCtx, id); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})
	_ = pageObj.Set("evaluate", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.evaluate requires a function or expression"))
		}
		var expr string
		arg0 := call.Arguments[0]
		if _, isCallable := goja.AssertFunction(arg0); isCallable {
			fnSrc := arg0.String()
			if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
				argJSON, err := json.Marshal(call.Arguments[1].Export())
				if err != nil {
					throw(fmt.Errorf("page.evaluate argument must be JSON-serializable: %w", err))
				}
				expr = fmt.Sprintf("(%s)(%s)", fnSrc, string(argJSON))
			} else {
				expr = fmt.Sprintf("(%s)()", fnSrc)
			}
		} else {
			expr = arg0.String()
		}
		res, err := m.Evaluate(runCtx, id, expr)
		if err != nil {
			throw(err)
		}
		return vm.ToValue(res)
	})
	_ = pageObj.Set("waitForTimeout", func(call goja.FunctionCall) goja.Value {
		ms := 250
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) {
			ms = int(call.Arguments[0].ToInteger())
		}
		if ms < 0 {
			ms = 0
		}
		if ms > 29000 {
			ms = 29000
		}
		select {
		case <-runCtx.Done():
			throw(runCtx.Err())
		case <-time.After(time.Duration(ms) * time.Millisecond):
		}
		return goja.Undefined()
	})
	_ = pageObj.Set("waitForLoadState", func(call goja.FunctionCall) goja.Value {
		state := "load"
		if len(call.Arguments) > 0 && !goja.IsUndefined(call.Arguments[0]) {
			if s := call.Arguments[0].String(); s != "" {
				state = s
			}
		}
		if _, err := m.Wait(runCtx, id, WaitOptions{
			Conditions: []WaitCondition{{Kind: "load", State: state}},
		}); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})
	_ = pageObj.Set("waitForURL", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.waitForURL requires a URL or glob pattern"))
		}
		pat := call.Arguments[0].String()
		cond := WaitCondition{Kind: "url"}
		if strings.ContainsAny(pat, "*?") {
			cond.Glob = pat
		} else {
			cond.Exact = pat
		}
		timeout := 10000
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
			if opts, ok := call.Arguments[1].Export().(map[string]any); ok {
				if t, ok := opts["timeout"].(int64); ok && t > 0 {
					timeout = int(t)
				}
			}
		}
		if _, err := m.Wait(runCtx, id, WaitOptions{TimeoutMs: timeout, Conditions: []WaitCondition{cond}}); err != nil {
			throw(err)
		}
		return goja.Undefined()
	})
	_ = pageObj.Set("waitForSelector", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.waitForSelector requires a selector"))
		}
		sel := call.Arguments[0].String()
		state := "visible"
		timeout := 10000
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
			if opts, ok := call.Arguments[1].Export().(map[string]any); ok {
				if s, ok := opts["state"].(string); ok && s != "" {
					state = s
				}
				if t, ok := opts["timeout"].(int64); ok && t > 0 {
					timeout = int(t)
				}
			}
		}
		if _, err := m.Wait(runCtx, id, WaitOptions{
			TimeoutMs:  timeout,
			Conditions: []WaitCondition{{Kind: "target", Selector: sel, State: state}},
		}); err != nil {
			throw(err)
		}
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, "", sel, nil)
	})
	_ = pageObj.Set("waitForFunction", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.waitForFunction requires a function or expression"))
		}
		arg0 := call.Arguments[0]
		expr := arg0.String()
		if _, isCallable := goja.AssertFunction(arg0); isCallable {
			expr = fmt.Sprintf("(%s)()", expr)
		}
		timeout := 10 * time.Second
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Arguments[1]) {
			if opts, ok := call.Arguments[1].Export().(map[string]any); ok {
				if t, ok := opts["timeout"].(int64); ok && t > 0 {
					timeout = time.Duration(min(int(t), 30000)) * time.Millisecond
				}
			}
		}
		val, err := m.WaitFor(runCtx, id, expr, timeout)
		if err != nil {
			throw(err)
		}
		return vm.ToValue(val)
	})
	_ = pageObj.Set("locator", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.locator requires a selector"))
		}
		sel := call.Arguments[0].String()
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, "", sel, nil)
	})
	_ = pageObj.Set("ref", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.ref requires a snapshot ref"))
		}
		r := call.Arguments[0].String()
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, r, "", nil)
	})
	_ = pageObj.Set("getByRole", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.getByRole requires a role"))
		}
		role := call.Arguments[0].String()
		name, exact := parseExactOption(call, 1)
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, "", "", &LocatorOptions{
			Kind:  "role",
			Role:  role,
			Name:  name,
			Exact: exact,
		})
	})
	_ = pageObj.Set("getByText", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.getByText requires text"))
		}
		text := call.Arguments[0].String()
		_, exact := parseExactOption(call, 1)
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, "", "", &LocatorOptions{
			Kind:  "text",
			Text:  text,
			Exact: exact,
		})
	})
	_ = pageObj.Set("getByLabel", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.getByLabel requires text"))
		}
		text := call.Arguments[0].String()
		_, exact := parseExactOption(call, 1)
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, "", "", &LocatorOptions{
			Kind:  "label",
			Text:  text,
			Exact: exact,
		})
	})
	_ = pageObj.Set("getByPlaceholder", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.getByPlaceholder requires text"))
		}
		text := call.Arguments[0].String()
		_, exact := parseExactOption(call, 1)
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, "", "", &LocatorOptions{
			Kind:  "placeholder",
			Text:  text,
			Exact: exact,
		})
	})
	_ = pageObj.Set("getByTestId", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Arguments[0]) {
			throw(fmt.Errorf("page.getByTestId requires a test id"))
		}
		val := call.Arguments[0].String()
		return makeTargetLocatorObj(vm, m, runCtx, id, workspaceRoot, "", "", &LocatorOptions{
			Kind:  "testId",
			Value: val,
		})
	})
	_ = pageObj.Set("logs", func(call goja.FunctionCall) goja.Value {
		res, err := m.Logs(id, LogsOptions{})
		if err != nil {
			throw(err)
		}
		return vm.ToValue(res)
	})

	_ = vm.Set("page", pageObj)

	wrapped := fmt.Sprintf("(async function() {\n%s\n})()", code)
	val, err := vm.RunString(wrapped)
	if err != nil {
		return RunResult{}, fmt.Errorf("browser_run failed: %w", err)
	}

	var exported any
	if val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) {
		if p, ok := val.Export().(*goja.Promise); ok {
			switch p.State() {
			case goja.PromiseStateFulfilled:
				if p.Result() != nil && !goja.IsUndefined(p.Result()) && !goja.IsNull(p.Result()) {
					exported = p.Result().Export()
				}
			case goja.PromiseStateRejected:
				return RunResult{}, fmt.Errorf("browser_run failed: %v", p.Result().Export())
			default:
				return RunResult{}, fmt.Errorf("browser_run failed: script returned an unresolved Promise")
			}
		} else {
			exported = val.Export()
		}
	}

	if exported != nil {
		if b, mErr := json.Marshal(exported); mErr == nil && len(b) > 262144 {
			return RunResult{}, fmt.Errorf("browser_run result exceeded 256 KiB limit")
		}
	}

	info := t.info()
	return RunResult{
		TabID:  id,
		URL:    info.URL,
		Title:  info.Title,
		Value:  exported,
		Logs:   logs,
		Errors: m.DrainNewErrors(id),
	}, nil
}
