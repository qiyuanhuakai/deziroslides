-- This module only projects external records. It has no scoring algorithm.
local function axes(a)
    local keys, labels = {}, {}
    for i, v in ipairs(a) do keys[i], labels[i] = v.id, v.label end
    return keys, labels
end

local function symbols(input, style)
    local ids, labels = axes(input.columns)
    local g = { type="string", columns=ids, columnLabels=labels, rows={}, rowLabels={}, cells={},
                style=style, view={columns=8, rows=8, follow=true} }
    local rule = "列区间含两端"
    assert(input.gap ~= input.missing, "gap and missing glyphs must differ")
    for i, row in ipairs(input.rows) do
        assert(#row.symbols == #ids, "symbol count differs from columns for " .. row.id)
        local a, b, n = "s." .. row.id, "p." .. row.id, row.start
        g.rows[2*i-1], g.rows[2*i] = a, b
        g.rowLabels[2*i-1], g.rowLabels[2*i] = row.name, "原位置"
        rule = rule .. "   " .. row.name .. " " .. n .. (row.direction == 1 and " →" or " ←")
        for j, token in ipairs(row.symbols) do
            local pos = "·"
            if token ~= input.gap then
                pos = tostring(n)
                n = n + row.direction
            end
            -- A missing symbol advances the original coordinate, a gap does not.
            g.cells[#g.cells+1] = {row=a, column=ids[j], value=token}
            g.cells[#g.cells+1] = {row=b, column=ids[j], value=pos}
        end
    end
    return g, rule
end

local function generate(input)
    assert(not input.requested or input.requested == input.parameters,
           "结果待更新。参数已变化，请提供对应版本的结果。The recorded result needs updating.")
    local m = input.matrix
    local show = m and m.events and #m.events > 0
    if m then
        assert(m.revision == input.revision, "result revision mismatch")
        if m.path and #m.path > 0 then
            assert(show, "a recorded path needs supplied cell events")
            assert(m.rule, "record the path selection rule")
        end
    end
    local a, ink, muted = input.accent, "#F2F7FF", "#AFC1D7"
    local gold, trail = "#FFC877", "#2C78CB"
    local style = { fill="#1C3048", ink=ink, header=muted, accent=a, source=gold, trail=trail, missing="—", pending="·" }
    local grid, rule = symbols(input, style)
    local els, stops, events = {}, {}, {}
    local function add(e) els[#els+1]=e end
    local function rect(id,x,y,w,h,color)
        add({id=id, kind="rect", x=x, y=y, width=w, height=h, fill=color})
    end
    local function label(id,x,y,w,size,s,col,bold)
        add({id=id, kind="text", x=x, y=y, width=w, height=size*1.48, text=s,
             fontSize=size, bold=bold, fill=col, align="left"})
    end
    rect("paper",0,0,1280,720,"#0C182A")
    rect("bar",53,33,5,31,a)
    label("category",73,32,285,20,"记录回放   /   " .. input.revision,a,true)
    label("title",53,74,764,37,show and "对齐列、原位置与已记录的路径" or "对齐列与原位置",ink,true)
    label("mode",855,42,385,18,show and "展示已提供的记录，未重新计算" or "仅有终态，未提供计算记录",muted)
    rect("divider",53,136,1174,2,"#2D415C")
    add({id="symbols",kind="grid",x=52,y=155,width=show and 727 or 1176,height=245,grid=grid})
    label("direction",55,418,735,19,rule,muted)
    if show then
        local rows, rlabels = axes(m.rows)
        local cols, clabels = axes(m.columns)
        add({id="scores",kind="grid",x=827,y=152,width=402,height=277,
             grid={type="number", rows=rows, columns=cols, rowLabels=rlabels, columnLabels=clabels,
                   view={columns=7,rows=6,follow=true}, style=style}})
        label("legend",830,444,400,16,"· 未记录     — 缺失     金框 来源     蓝色 路径",muted)
        label("tie",830,492,399,18,m.rule or "按原始记录顺序展示",gold,true)
        label("params",830,536,399,18,input.parameters,muted)
    else
        label("legend",841,418,390,19,input.gap .. " 空位      " .. input.missing .. " 缺失",muted)
    end
    rect("rule",53,475,53,4,a)
    label("caption",53,499,740,28,"先按列对照，再看原位置",ink,true)
    label("detail",53,554,749,20,"空位 " .. input.gap .. " 不占原位置，缺失符号 " .. input.missing .. " 占一个位置。",muted)
    rect("footer",53,632,1174,2,"#2D415C")
    label("source",54,656,840,17,input.source .. "   /   " .. input.method,muted)
    label("status",914,653,320,18,show and "输入为独立的矩阵记录" or "只展示输入中的对齐列",a,true)

    local active, groups
    groups = {}
    local function stop(key,q)
        if key ~= active then
            assert(not groups[key], "interleaved groups in recorded result")
            active = key
            stops[#stops+1] = {id=key,name=q.caption,duration=230}
            groups[key] = stops[#stops]
        end
        local s=groups[key]
        s.name=q.caption
        if q.note then s.note = (s.note and s.note .. "\n" or "") .. q.note end
    end
    local function event(id,kind,target,params)
        local e=params or {}
        e.id,e.kind,e.target,e.revision,e.milestone=id,kind,target,input.revision,active
        events[#events+1]=e
    end
    local function set(id,element,v)
        event(id.."/"..element,"value.set",{entity=element,field="text"},{value=v})
    end
    local function narrate(k,q)
        set(k,"caption",q.caption)
        set(k,"detail",q.detail)
    end
    local function mark(k,first,last)
        if first then
            event(k.."/span","range.mark",{entity="symbols"},{span={first=first,last=last or first,color=a}})
        else
            event(k.."/clear","range.clear",{entity="symbols"})
        end
    end
    for _,q in ipairs(input.highlights or {}) do
        local k="region/"..q.id
        stop(k,q)
        mark(k,q.first,q.last)
        narrate(k,q)
    end
    if show then
        local known, final = {}, nil
        for i,q in ipairs(m.events) do
            local k="cell/"..q.id
            assert((q.value ~= nil) ~= (q.missing == true), "need one value or explicit missing marker")
            local sources
            if q.sources then
                sources={}
                for j,s in ipairs(q.sources) do
                    assert(known[s], "missing or future source " .. s)
                    sources[j]="cell/"..s
                end
            end
            known[q.id]=true
            stop(input.route=="full" and k or "group/"..q.group,q)
            event(k,"value.set",{entity="scores",row=q.row,column=q.column},{value=q.value,sources=sources})
            if m.final and q.row==m.final.row and q.column==m.final.column then final=q.value end
            if input.route=="full" or not m.events[i+1] or m.events[i+1].group~=q.group then
                mark(k,q.atColumn)
                narrate(k,q)
                set(k,"status",q.row .. "   /   " .. q.column .. "     " .. (q.value==nil and "缺失" or tostring(q.value)))
            end
        end
        if m.final then
            assert(final == m.final.score,"declared score differs from the recorded cell")
        end
        for i,q in ipairs(m.path or {}) do
            if i==1 and m.final then
                assert(m.final.row==q.row and m.final.column==q.column,"path must start at the supplied endpoint")
            end
            local k="visit/"..q.id
            stop(k,q)
            event(k,"cell.visit",{entity="scores",row=q.row,column=q.column})
            mark(k,q.atColumn)
            narrate(k,q)
            if m.final then set(k,"status","记录的终点分数     " .. tostring(m.final.score)) end
        end
    end
    local result={name=input.source,method=input.method,revision=input.revision,convention=rule,
                  parameters={settings=input.parameters,gap=input.gap,missing=input.missing,route=input.route,
                              pathRule=show and m.rule or nil}}
    return {width=1280,height=720,title=show and "对齐列与已记录的路径" or "对齐列与原位置",background="#0C182A",initial={entities=els},result=result,
            events=#events>0 and events or nil,stops=#stops>0 and stops or nil}
end

return {generate=generate}
