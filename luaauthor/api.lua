-- Installed by the host in a fresh, disposable state. These constructors
-- describe intent. They have no document, command, path or process handle.
local input = ...
local assert, type, ipairs, keys, pcall, error = assert, type, ipairs, keys, pcall, error
local scenes, names, building = {}, {}, false
local nodes, samples, count = nil, 0, 0
local function copy(t)
    assert(type(t) == "table", "expected a record")
    local out = {}
    for _, k in ipairs(keys(t)) do out[k] = t[k] end
    return out
end
local function write()
    assert(not building, "compute and point functions must be pure")
end
dzs = {api_version="1"}
function dzs.dataset(id)
    local d = assert(input.datasets[id], "dataset unavailable")
    return {id=id, revision=d.revision, key=d.key, rows=d.rows}
end
function dzs.compute(id, spec, fn)
    write()
    assert(type(id) == "string" and type(fn) == "function", "invalid compute node")
    building = true
    local ok, result = pcall(fn)
    building = false
    if not ok then error(result) end
    assert(result ~= nil, "compute must return data")
    local node = copy(spec)
    node.id, node.value = id, result
    nodes = nodes or {}
    nodes[#nodes+1] = node
    return result
end
function dzs.scene(id, options)
    write()
    assert(type(id) == "string", "scene expects an id")
    if names[id] then
        assert(not options, "duplicate scene options")
        return names[id]
    end
    local sc = copy(options or {})
    sc.id = id
    scenes[#scenes+1] = sc
    local s, step = {}, nil
    names[id] = s
    local function emit(kind, fields, target, when)
        write()
        count = count + 1
        assert(count <= 8192, "too many authoring operations")
        sc.items = sc.items or {}
        local op = {kind=kind, fields=copy(fields), target=target, step_id=when}
        sc.items[#sc.items+1] = op
        return op
    end
    local function object(kind, fields)
        local op = emit(kind, fields, nil, fields.step_id or step)
        op.fields.step_id = nil
        local handle = {id=fields.id}
        function handle:animate(action)
            local a = emit("motion", action, op.fields.id, action.step_id or step)
            a.fields.step_id = nil
            return self
        end
        function handle:draw(action)
            local a = copy(action)
            a.kind = "trace"
            return self:animate(a)
        end
        function handle:bind(binding)
            write()
            assert(not op.fields.bind, "duplicate binding")
            op.fields.bind = copy(binding)
            return self
        end
        return handle
    end
    function s:step(opts, fn)
        if type(opts) == "string" then opts = {id=opts} end
        local previous = step
        step = emit("step", opts).fields.id
        if fn then fn(self); step = previous end
        return self
    end
    function s:parameter(spec)
        emit("parameter", spec)
        local values = input.parameters[id] or input.parameters['*'] or {}
        local v = values[spec.id]
        if v == nil then return spec.default end
        return v
    end
    function s:curve(spec)
        write()
        local n = spec.samples
        assert(type(n) == "number" and n % 1 == 0 and n >= 2 and n <= 32768, "invalid sample count")
        samples = samples + n
        assert(samples <= 100000, "sample budget exceeded")
        local a, b = spec.range[1], spec.range[2]
        assert(type(a) == "number" and type(b) == "number" and a < b, "invalid parameter range")
        local denom = spec.closed and n or n-1
        local coords = {}
        building = true
        for i=0,n-1 do
            local x, y = spec.point(a + (b-a)*i/denom)
            assert(type(x) == "number" and type(y) == "number", "point must return x, y")
            coords[2*i+1], coords[2*i+2] = x, y
        end
        building = false
        local fields = copy(spec)
        fields.point, fields.range, fields.samples = nil, nil, nil
        fields.points = coords
        return object("curve", fields)
    end
    function s:batch(kind, spec)
        local opts = copy(spec)
        opts.kind = kind
        opts.data = spec.data.id
        return object("batch", opts)
    end
    function s:scatter(spec) return self:batch("circle", spec) end
    function s:chart(spec)
        local opts = copy(spec)
        opts.data = spec.data.id
        return object("chart", opts)
    end
    function s:select(query)
        local sel = {}
        function sel:style(change)
            emit("select", {query=query, change=change})
            return self
        end
        function sel:translate(dx, dy) return self:style{dx=dx, dy=dy} end
        return sel
    end
    function s:control(spec) emit("control", spec) end
    function s:event(spec) emit("event", spec) end
    for _, kind in ipairs({"text","formula","shape","path","component"}) do
        s[kind] = function(self, opts) return object(kind, opts) end
    end
    return s
end
return function(value)
    assert(value == nil, "use scene constructors instead of returning document data")
    assert(#scenes > 0, "at least one scene required")
    return {scenes=scenes, nodes=nodes}
end
