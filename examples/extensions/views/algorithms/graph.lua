local function generate(q)
    local ink, muted, green, gold = "#122541","#415875","#007B66","#EBAC40"
    local items,edges,events,steps,tracks = {},{},{},{},{}
    local function add(o) items[#items+1]=o end
    local function label(key,x,y,w,size,text,fill)
        add({kind="text",id=key,x=x,y=y,width=w,height=size*1.48,text=text,fontSize=size,bold=true,fill=fill})
    end
    local function rule(key,x,y,w,h,fill)
        add({kind="rect",id=key,x=x,y=y,width=w,height=h,fill=fill})
    end
    rule("paper",0,0,1280,720,"#F5F8FC")
    rule("accent",54,37,33,6,green)
    label("topic",100,27,950,18,"图的变化     /     "..q.revision,green)
    label("title",53,71,1170,37,q.title,ink)
    rule("head",55,142,1170,2,"#D8E0EB")
    rule("base",55,562,1170,2,"#D8E0EB")
    label("story",55,586,1170,23,q.caption,ink)
    label("source",55,651,1040,17,q.source,muted)

    local present,wires,xpos,ypos = {},{},{},{}
    local function node(n)
        assert(not present[n.id],"duplicate node")
        present[n.id]=true
        local x,y=80+(n.column-1)*248,178+(n.row-1)*65
        xpos[n.id],ypos[n.id]=x,y
        return {id="node/"..n.id,kind="rect",x=x,y=y,width=128,height=76,radius=19,
                fill=n.fill,text=n.label,fontSize=28,bold=true,role="vertex"}
    end
    local function edge(e)
        assert(present[e.a] and present[e.b],"edge requires live endpoints")
        return {id="edge/"..e.id,from="node/"..e.a,to="node/"..e.b,stroke=e.color,width=e.width,role="arc"}
    end
    for _,n in ipairs(q.nodes) do add(node(n)) end
    for _,e in ipairs(q.links) do wires[e.id]=true;edges[#edges+1]=edge(e) end
    for _,s in ipairs(q.stages) do
        local stop="scene/"..s.id
        steps[#steps+1]={id=stop,name=s.title,note=s.note,duration=s.moves and 560 or 240}
        local function emit(id,kind,target,params)
            local ev=params or {}
            ev.id,ev.kind,ev.milestone,ev.revision,ev.target=s.id.."/"..id,kind,stop,q.revision,target
            events[#events+1]=ev
            return ev.id
        end
        for _,k in ipairs(s.unlink or {}) do
            assert(wires[k],"unknown edge")
            emit("remove-edge/"..k,"relation.remove",{entity="edge/"..k})
            wires[k]=nil
        end
        local removed={}
        for _,k in ipairs(s.remove or {}) do
            assert(present[k],"missing node")
            removed[k]=emit("remove-node/"..k,"entity.remove",{entity="node/"..k})
            present[k]=nil
        end
        for _,n in ipairs(s.add or {}) do
            local source={}
            for i,k in ipairs(n.parents) do
                assert(removed[k],"parent was not replaced at this step")
                source[i]=removed[k]
            end
            local v=node(n)
            emit("add/"..n.id,"entity.add",{entity=v.id},{new=v,sources=source})
        end
        for _,e in ipairs(s.links or {}) do
            local v=edge(e)
            emit("wire/"..e.id,"relation.set",{entity=v.id},{relation=v})
            wires[e.id]=true
        end
        for _,p in ipairs(s.moves or {}) do
            assert(present[p.id] and not removed[p.id],"invalid movement")
            local function move(field,old,new)
                if old~=new then
                    tracks[#tracks+1]={milestone=stop,target={entity="node/"..p.id,field=field},
                                      keys={{t=0,value=old,ease="smooth"},{t=1,value=new}}}
                end
                return new
            end
            xpos[p.id]=move("x",xpos[p.id],80+(p.column-1)*248)
            ypos[p.id]=move("y",ypos[p.id],178+(p.row-1)*65)
        end
        emit("title","value.set",{entity="title",field="text"},{value=s.title})
        emit("story","value.set",{entity="story",field="text"},{value=s.caption})
    end
    return {width=1280,height=720,title=q.title,background="#F5F8FC",initial={entities=items,relations=edges},events=events,stops=steps,
            tracks=#tracks>0 and tracks or nil,
            result={name=q.source,method="Recorded graph",revision=q.revision,convention="Fixed positions for unchanged vertices"}}
end
return {generate=generate}
