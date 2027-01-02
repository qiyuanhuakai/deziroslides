-- Display precomputed samples and supplied intervals on one coordinate axis.
local function generate(q)
    local width, left, bottom = 1016, 183, 538
    local dark, ink, muted, accent, sky, pointer = "#101D30","#F3F7FC","#A5BAD4","#67E4C9","#80BBFF","#FFCA70"
    local items,layers,hidden,events,steps = {},{},{},{},{}
    local function add(o) items[#items+1]=o end
    local function label(k,x,y,w,size,text,color)
        add({kind="text",id=k,x=x,y=y,width=w,height=size*1.5,fontSize=size,text=text,fill=color,bold=true})
    end
    local function rect(k,x,y,w,h,color)
        add({kind="rect",id=k,x=x,y=y,width=w,height=h,fill=color})
    end
    local function layer(k,detail,kind,color,weight)
        local v={kind=kind,id=k,width=weight,height=weight,fill=color,keys={},x={},y={},source=q.source,revision=q.revision}
        if kind=="line" then v.endX,v.endY={},{} end
        if kind=="label" then v.labels={} end
        if detail then hidden[#hidden+1]=k end
        layers[#layers+1]=v
        return v
    end
    local function mark(l,k,x,y,x2,y2)
        local i=#l.keys+1
        l.keys[i],l.x[i],l.y[i]=k,x,y
        if l.endX then l.endX[i],l.endY[i]=x2,y2 end
        if l.labels then l.labels[i]=x2 end
    end
    assert(q.lo<q.hi and q.from>=q.lo and q.to<=q.hi and q.from<q.to,"invalid focus span")
    assert(q.pin>=q.from and q.pin<q.to,"mark is outside the selected interval")
    local function span(a,b) return "["..a..", "..b..")" end
    local full, selected = span(q.lo,q.hi),span(q.from,q.to)
    local scale = q.max
    local pinvalue,old
    for _,s in ipairs(q.samples) do
        assert(s.pos>=q.lo and s.pos<q.hi and (not old or old<s.pos),"sample positions must increase")
        assert(s.value<=scale,"sample exceeds scale")
        if s.pos==q.pin then pinvalue=s.value end
        old=s.pos
    end
    assert(pinvalue, "pin requires an exact recorded value")
    local direction = q.direction==1 and "坐标递增  →" or "←  坐标递减"
    rect("background",0,0,1280,720,dark)
    label("kicker",55,31,610,18,"共享坐标    /    "..q.revision,accent)
    label("bounds",878,31,340,17,direction.."     左闭右开",muted)
    label("title",53,72,1160,35,"区间标注和信号轨道共用一条横轴",ink)
    rect("top",53,136,1174,2,"#2E4663")
    label("first",53,207,122,19,q.lanes[1],accent)
    label("second",53,260,122,19,q.lanes[2],sky)
    label("scale",52,343,126,17,q.unit,muted)
    label("zero",111,523,60,17,"0",muted)
    label("high",111,368,60,17,tostring(scale),muted)
    label("context",56,577,751,21,"总览 "..full.."    每一列保留组内最小值和最大值。",ink)
    label("credit",56,656,1146,16,q.source.."     /     竖线为范围，圆点为均值。局部视图逐点显示原值。",muted)
    rect("base",54,630,1170,2,"#2E4663")
    rect("axis",left,177,width,2,"#526A88")
    rect("signal",left,538,width,2,"#526A88")
    rect("reference",left,377,width,1,"#324D68")

    local function view(detail,lo,hi,prefix,block)
        local function x(v)
            local p=(v-lo)/(hi-lo)
            if q.direction==-1 then p=1-p end
            return left+p*width
        end
        local function y(v) return bottom-v/scale*160 end
        local ticks=layer(prefix.."ticks",detail,"label",muted,16)
        for i=0,4 do
            local t=lo+math.floor((hi-lo)*i/4)
            mark(ticks,"tick"..i,x(t),161,tostring(t))
        end
        local lanes={}
        local names
        for _,s in ipairs(q.intervals) do
            assert(s.first<s.last and s.first>=q.lo and s.last<=q.hi,"invalid interval")
            local a,b=math.max(lo,s.first),math.min(hi,s.last)
            if b>a then
                local k=s.lane
                local v=lanes[k]
                if not v then
                    v=layer(prefix.."lane"..k,detail,"line",k==1 and accent or sky,13)
                    lanes[k]=v
                end
                local yy=170+53*k
                mark(v,s.id,x(a),yy,x(b),yy)
                if math.abs(x(b)-x(a))>94 then
                    if not names then names=layer(prefix.."names",detail,"label",ink,16) end
                    local arrow=s.direction==q.direction and " →" or " ←"
                    mark(names,s.id,(x(a)+x(b))/2,yy+22,s.name..arrow)
                end
            end
        end
        local dots=layer(prefix.."values",detail,"circle",sky,detail and 7 or 10)
        local lines=layer(prefix.."lines",detail,"line",detail and "#4774A1" or "#5994CE",detail and 2 or 4)
        local group,prevx,prevy
        local function flush()
            if not group then return end
            local u=x((group.first+group.last)/2)
            local mean=group.sum/group.n
            local k=group.k
            mark(dots,k,u,y(mean))
            dots.values=dots.values or {}
            dots.values[#dots.keys]=mean
            if detail then
                if prevx then mark(lines,k,prevx,prevy,u,y(mean)) end
                prevx,prevy=u,y(mean)
            else
                mark(lines,k,u,y(group.low),u,y(group.high))
            end
        end
        for _,s in ipairs(q.samples) do
            if s.pos>=lo and s.pos<hi then
                if not group or group.n==block then
                    flush()
                    group={k=s.id,n=0,first=s.pos,low=s.value,high=s.value,sum=0}
                end
                group.n=group.n+1
                group.sum=group.sum+s.value
                group.low=math.min(group.low,s.value)
                group.high=math.max(group.high,s.value)
                group.last=s.pos
            end
        end
        flush()
        assert(#dots.keys>=2,"need at least two sample groups")
        local pointerLine=layer(prefix.."pin",detail,"line",pointer,2)
        mark(pointerLine,"selected",x(q.pin),181,x(q.pin),548)
        local point=layer(prefix.."spot",detail,"circle",pointer,14)
        mark(point,"selected",x(q.pin),y(pinvalue))
        return x
    end
    local x=view(false,q.lo,q.hi,"wide",q.bin)
    view(true,q.from,q.to,"zoom",1)
    add({id="shade",kind="rect",x=math.min(x(q.from),x(q.to)),width=math.abs(x(q.to)-x(q.from)),y=181,height=365,fill=pointer,opacity=.14,visible=false})
    label("readout",807,578,422,19,"选中位置 "..q.pin.."    记录值 "..pinvalue,pointer)
    local function stop(key,title,caption,zoom,shade)
        steps[#steps+1]={id=key,name=title,duration=230}
        local function set(k,f,v)
            events[#events+1]={id=key.."/"..k,kind="value.set",target={entity=k,field=f},value=v,milestone=key,revision=q.revision}
        end
        set("title","text",title)
        set("context","text",caption)
        set("shade","visible",shade)
        if zoom~=nil then
            for _,v in ipairs(layers) do set(v.id,"visible",(string.sub(v.id,1,4)=="zoom")==zoom) end
        end
    end
    stop("mark","选中区间 "..selected,"黄色区域在每条轨道上指向同一段坐标。",nil,true)
    stop("focus","局部放大后，逐点读取原始数值","局部 "..selected.."    纵轴量程保持不变。黄色标记仍指向位置 "..q.pin.."。",true,false)
    stop("return","返回总览，定位同一个标记","总览 "..full.."    金色圆点保留位置 "..q.pin.." 的原值 "..pinvalue.."。",false,true)
    return {width=1280,height=720,title="区间标注与信号",background=dark,initial={entities=items,layers=layers,hiddenLayers=hidden},stops=steps,events=events,
        result={name=q.source,method="Recorded intervals and samples",revision=q.revision,convention=direction.."  [start, end)",parameters={bin=q.bin,lo=q.lo,hi=q.hi,pin=q.pin,unit=q.unit}}}
end
return {generate=generate}
