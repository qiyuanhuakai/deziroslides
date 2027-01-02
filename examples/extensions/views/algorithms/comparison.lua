-- One input table, stable record IDs and fixed axes throughout the lesson.
local function generate(q)
    local paper,ink,muted,accent,point = "#F6F8FC","#112945","#425E7B","#C34911","#167B76"
    local low,high,selected = "#D9F3F6","#165699","#FFB46B"
    local items,events,stops = {},{},{}
    local function add(o) items[#items+1]=o end
    local function text(k,x,y,w,size,value,color)
        add({id=k,kind="text",x=x,y=y,width=w,height=size*1.6,fontSize=size,text=value,fill=color,bold=true})
    end
    local function rect(k,x,y,w,h,color)
        add({id=k,kind="rect",x=x,y=y,width=w,height=h,fill=color})
    end
    local function layer(k,kind,color,size)
        return {id=k,kind=kind,width=size,height=size,fill=color,source=q.source,revision=q.revision,keys={},x={},y={}}
    end
    local function x(v) return 689+4.83*v end
    local function y(v) return 509-2.98*v end
    local dots,labels=layer("points","circle",point,17),layer("names","label",ink,17)
    labels.labels,dots.values={},{}
    local first,second,taken,missing=nil,nil,{},0
    local function keep(r) return r.y and r.x>=q.threshold end
    for _,r in ipairs(q.rows) do
        if r.y then
            local n=#dots.keys+1
            dots.keys[n],dots.x[n],dots.y[n],dots.values[n]=r.id,x(r.x),y(r.y),r.y
            labels.keys[n],labels.x[n],labels.y[n],labels.labels[n]=r.id,x(r.x),y(r.y)-24,r.label
            if keep(r) then
                -- Stable descending order. Equal values retain their input order.
                local j=#taken+1
                while j>1 and taken[j-1].x<r.x do
                    taken[j]=taken[j-1]
                    j=j-1
                end
                taken[j]=r
                if r.id==q.choose then first=r end
                if r.id==q.next then second=r end
            end
        else
            missing=missing+1
        end
    end
    assert(first and second and first~=second,"choose two different surviving rows with X and Y")
    rect("paper",0,0,1280,720,paper)
    rect("flag",55,38,31,5,point)
    text("kicker",101,27,572,18,"同一批记录     /     "..q.revision,point)
    text("summary",832,27,391,18,#q.rows.." 行      "..missing.." 行缺 Y      "..#dots.keys.." 个点",muted)
    text("title",53,70,1160,36,"每个点对应热图中的一行",ink)
    rect("rule",55,140,1170,2,"#D4DFEB")
    local function matrix(id,records,visible)
        local g={rows={},rowLabels={},columns={"x","y"},columnLabels={"X","Y"},type="number",cells={},
            style={fill="#E6EAF0",ink=muted,header=ink,missing="缺失",accent=selected,scale={min=0,max=100,low=low,high=high}}}
        for i,r in ipairs(records) do
            g.rows[i],g.rowLabels[i]=r.id,r.label
            g.cells[#g.cells+1]={row=r.id,column="x",value=r.x}
            g.cells[#g.cells+1]={row=r.id,column="y",value=r.y}
        end
        add({id=id,kind="grid",grid=g,x=55,y=154,width=444,height=math.min(375,(#records+.8)*67),visible=visible})
    end
    matrix("all",q.rows,true)
    matrix("ranked",taken,false)
    rect("lo",131,541,23,15,low)
    text("loValue",164,535,53,18,"0",muted)
    rect("hi",227,541,23,15,high)
    text("hiValue",260,535,66,18,"100",muted)
    rect("sel",342,541,23,15,selected)
    text("selValue",375,535,106,18,"当前值",muted)
    text("y",601,192,31,19,"Y",ink)
    text("x",1206,492,39,19,"X",ink)
    for j=0,4 do
        local v=j*25
        rect("row"..j,x(0),y(v),483,1.6,j==0 and muted or "#D3DFE9")
        text("value"..j,637,y(v)-14,48,17,tostring(v),muted)
        text("tick"..j,x(v)-9,520,43,17,tostring(v),muted)
    end
    rect("axis",x(0),y(100),1.6,298,muted)
    rect("cut",x(q.threshold)-1,202,2,308,accent)
    text("condition",x(q.threshold)-59,150,162,18,"阈值   X ≥ "..q.threshold,accent)
    rect("footer",55,580,1170,2,"#D4DFEB")
    text("context",55,593,1173,23,"两轴和颜色均使用原值。缺少 Y 的记录留在表内，不绘制散点。",ink)
    text("credit",55,651,1170,17,q.source.."     /     原值 0–100     ·     按记录 ID 关联两图",muted)
    local function step(id,title,caption)
        stops[#stops+1]={id=id,name=title,duration=220}
        local function put(target,field,value,key)
            events[#events+1]={id="change"..(#events+1),kind="value.set",target={entity=target,field=field,key=key},value=value,milestone=id,revision=q.revision}
        end
        put("title","text",title)
        put("context","text",caption)
        return put
    end
    local function focus(id,r,grid)
        events[#events+1]={id=id.."Cell",kind="cell.focus",target={entity=grid,row=r.id,column="y"},milestone=id,revision=q.revision}
    end
    local function highlight(put,r,on)
        put("points","fill",on and accent or point,r.id)
        put("points","radius",on and 12 or 8.5,r.id)
    end
    local function readout(r) return r.label.."    X = "..r.x.."，Y = "..r.y.."。" end
    local put=step("lookup","按记录定位 "..first.label,readout(first).."  热图突出 Y 值，散点图突出同一条记录。")
    highlight(put,first,true)
    focus("lookup",first,"all")
    put=step("filter","筛选后按 X 降序排列","保留 X ≥ "..q.threshold.." 且 Y 有值的 "..#taken.." 行。同值保持输入顺序。"..readout(first))
    put("summary","text","筛选后    "..#taken.." 行      "..#taken.." 个点")
    put("all","visible",false)
    put("ranked","visible",true)
    for _,r in ipairs(q.rows) do
        if r.y and not keep(r) then
            put("points","visible",false,r.id)
            put("names","visible",false,r.id)
        end
    end
    focus("filter",first,"ranked")
    put=step("compare","比较 "..second.label.." 与 "..first.label,readout(second).."  "..readout(first).."  两图仍使用相同的量程。")
    highlight(put,first,false)
    highlight(put,second,true)
    focus("compare",second,"ranked")
    put=step("restore","恢复输入顺序，保留当前选择",readout(second).."  被筛除的行已恢复，缺失值仍按原样标出。")
    put("summary","text",#q.rows.." 行      "..missing.." 行缺 Y      "..#dots.keys.." 个点")
    put("all","visible",true)
    put("ranked","visible",false)
    for _,r in ipairs(q.rows) do
        if r.y and not keep(r) then
            put("points","visible",true,r.id)
            put("names","visible",true,r.id)
        end
    end
    focus("restore",second,"all")
    return {width=1280,height=720,title="热图与散点图",background=paper,initial={entities=items,layers={dots,labels}},events=events,stops=stops,
        result={name=q.source,revision=q.revision,method="Identity scale; stable sort by X",parameters={threshold=q.threshold,order="desc",transform="identity"}}}
end
return {generate=generate}
