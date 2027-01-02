-- Keep the original asset intact. All rectangles are normalized source
-- coordinates. This component never estimates data values from pixels.
local function generate(q)
    local src="e0a5f358617576f4e04005798325d022f18a127fe70babf051917c95eafa802d"
    local dark,accent,ink,muted,focus="#102039","#60ECD1","#F5F9FF","#ACC3DE","#FBA750"
    local objects,events,tracks,stops={},{},{},{}
    local function add(o) objects[#objects+1]=o end
    local function text(id,x,y,w,size,value,fill,hidden)
        add({id=id,kind="text",x=x,y=y,width=w,height=size*1.6,fontSize=size,fill=fill,text=value,bold=true,visible=not hidden})
    end
    local function rect(id,x,y,w,h,fill,hidden)
        add({id=id,kind="rect",x=x,y=y,width=w,height=h,fill=fill,visible=not hidden})
    end
    local function image(id,x,y,w,h,crop,alt)
        add({kind="image",resource=src,id=id,x=x,y=y,width=w,height=h,crop=crop,text=alt})
    end
    local function step(id,name,duration)
        stops[#stops+1]={id=id,name=name,duration=duration,note=q.note}
    end
    local function change(stop,id,field,value,time)
        events[#events+1]={id=stop.."/"..id,kind="value.set",milestone=stop,at=time or 0,target={entity=id,field=field},value=value,revision=q.revision}
    end
    local function move(stop,id,field,from,to)
        tracks[#tracks+1]={milestone=stop,target={entity=id,field=field},keys={{t=0,value=from,ease="smooth"},{t=1,value=to}}}
    end
    local c=q.crop
    assert(c.x+c.width<=1 and c.y+c.height<=1,"crop is outside the original")
    assert(q.pin.x>=c.x and q.pin.x<=c.x+c.width and q.pin.y>=c.y and q.pin.y<=c.y+c.height,"annotation is outside the crop")
    local left,top,w,h=54,158,720,405
    local cx,cy,cw,ch=left+c.x*w,top+c.y*h,c.width*w,c.height*h
    local zoom=math.min(624/cw,318/ch)
    assert(zoom>1,"select a smaller detail")
    local sw,sh=cw*zoom,ch*zoom
    local sx,sy=911-sw/2,335-sh/2
    local ax,ay=sx+(q.pin.x-c.x)*w*zoom,sy+(q.pin.y-c.y)*h*zoom
    rect("background",0,0,1280,720,dark)
    rect("flag",54,36,36,5,accent)
    text("kicker",104,24,1000,19,"原图解读     /     "..q.revision,accent)
    text("title",52,70,1160,35,q.title,ink)
    rect("separator",54,134,1170,2,"#344D6E")
    image("original",left,top,w,h,nil,q.alt)
    rect("top",cx-3,cy-3,cw+6,3,focus)
    rect("bottom",cx-3,cy+ch,cw+6,3,focus)
    rect("left",cx-3,cy,3,ch,focus)
    rect("right",cx+cw,cy,3,ch,focus)
    text("prompt",824,265,404,26,q.prompt,focus)
    text("sub",824,319,404,21,"橙框标出所选区域。",muted)
    image("detail",cx,cy,cw,ch,c,q.detail)
    add({id="pin",kind="circle",x=ax,y=ay,radius=9,fill="#C14511",stroke="#FFFFFF",strokeWidth=3,visible=false})
    text("callout",594,513,630,23,q.annotation,focus,true)
    text("context",54,583,1172,21,"两处画面共用一张原图。局部注释仅说明图面信息。",ink)
    rect("rule",54,633,1170,2,"#344D6E")
    text("source",54,654,1175,17,q.source,muted)
    step("in",q.detail,520)
    step("explain",q.annotation,230)
    step("out","返回原图",520)
    change("in","prompt","visible",false)
    change("in","sub","visible",false)
    change("in","title","text",q.detail)
    change("explain","pin","visible",true)
    change("explain","callout","visible",true)
    change("out","pin","visible",false)
    change("out","callout","visible",false)
    change("out","title","text",q.title)
    change("out","prompt","visible",true,1)
    change("out","sub","visible",true,1)
    local function both(id,k,a,b)
        move("in",id,k,a,b)
        move("out",id,k,b,a)
    end
    both("detail","x",cx,sx)
    both("detail","y",cy,sy)
    both("detail","width",cw,sw)
    both("detail","height",ch,sh)
    both("original","opacity",1,.23)
    return {title=q.title,width=1280,height=720,background=dark,initial={entities=objects},stops=stops,events=events,tracks=tracks,
        result={revision=q.revision,name=q.source,method="Visual annotation only",convention="Normalized source coordinates, origin at top left"}}
end
return {generate=generate}
